package booking

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrConflict   = errors.New("booking conflict")
	ErrReferenced = errors.New("record is referenced")
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(ctx context.Context) ([]Booking, error) {
	rows, err := r.db.Query(ctx, `select id, room_id, check_in_date, check_out_date, status, total_price_cents, created_at, expires_at from bookings order by created_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	bookings := []Booking{}
	for rows.Next() {
		var b storedBooking
		if err := scanBooking(rows, &b); err != nil {
			return nil, err
		}
		guestIDs, err := r.guestIDs(ctx, b.ID)
		if err != nil {
			return nil, err
		}
		b.GuestIDs = guestIDs
		bookings = append(bookings, b.Public())
	}
	return bookings, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Booking, error) {
	b, err := r.getStored(ctx, id)
	if err != nil {
		return Booking{}, err
	}
	guestIDs, err := r.guestIDs(ctx, id)
	if err != nil {
		return Booking{}, err
	}
	b.GuestIDs = guestIDs
	return b.Public(), nil
}

func (r *Repository) HasActiveOverlap(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time, now time.Time) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `
		select exists (
			select 1 from bookings
			where room_id=$1
			  and check_in_date < $3
			  and check_out_date > $2
			  and (status = 'Confirmed' or (status = 'Pending' and expires_at > $4))
		)`, roomID, checkIn, checkOut, now).Scan(&exists)
	return exists, err
}

func (r *Repository) CreatePending(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, now time.Time) (Booking, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Booking{}, err
	}
	defer tx.Rollback(ctx)

	id := uuid.New()
	expiresAt := now.Add(PendingBookingTTL)
	_, err = tx.Exec(ctx, `
		insert into bookings (id, room_id, check_in_date, check_out_date, status, total_price_cents, created_at, expires_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8)`,
		id, roomID, checkIn, checkOut, StatusPending, totalPriceCents, now, expiresAt)
	if err != nil {
		return Booking{}, err
	}
	for _, guestID := range guestIDs {
		_, err = tx.Exec(ctx, `insert into booking_guests (id, booking_id, guest_id) values ($1,$2,$3)`, uuid.New(), id, guestID)
		if err != nil {
			return Booking{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Booking{}, err
	}
	return r.Get(ctx, id)
}

func (r *Repository) Confirm(ctx context.Context, id uuid.UUID, now time.Time) (Booking, error) {
	tag, err := r.db.Exec(ctx, `
		update bookings
		set status='Confirmed'
		where id=$1
		  and status='Pending'
		  and expires_at is not null
		  and expires_at > $2`, id, now)
	if err != nil {
		return Booking{}, err
	}
	if tag.RowsAffected() == 0 {
		b, getErr := r.getStored(ctx, id)
		if getErr != nil {
			return Booking{}, getErr
		}
		if b.Status == StatusPending {
			return Booking{}, ErrExpiredPending
		}
		return Booking{}, ErrInvalidTransition
	}
	return r.Get(ctx, id)
}

func (r *Repository) Cancel(ctx context.Context, id uuid.UUID) (Booking, error) {
	tag, err := r.db.Exec(ctx, `
		update bookings
		set status='Cancelled'
		where id=$1
		  and status in ('Pending', 'Confirmed')`, id)
	if err != nil {
		return Booking{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, getErr := r.getStored(ctx, id); getErr != nil {
			return Booking{}, getErr
		}
		return Booking{}, ErrInvalidTransition
	}
	return r.Get(ctx, id)
}

func (r *Repository) Complete(ctx context.Context, id uuid.UUID) (Booking, error) {
	tag, err := r.db.Exec(ctx, `
		update bookings
		set status='Completed'
		where id=$1
		  and status='Confirmed'`, id)
	if err != nil {
		return Booking{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, getErr := r.getStored(ctx, id); getErr != nil {
			return Booking{}, getErr
		}
		return Booking{}, ErrInvalidTransition
	}
	return r.Get(ctx, id)
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `delete from bookings where id=$1`, id)
	if isFKViolation(err) {
		return ErrReferenced
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) ExpirePending(ctx context.Context, now time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `update bookings set status='Expired' where status='Pending' and expires_at <= $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) getStored(ctx context.Context, id uuid.UUID) (storedBooking, error) {
	var b storedBooking
	row := r.db.QueryRow(ctx, `select id, room_id, check_in_date, check_out_date, status, total_price_cents, created_at, expires_at from bookings where id=$1`, id)
	if err := scanBooking(row, &b); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return storedBooking{}, ErrNotFound
		}
		return storedBooking{}, err
	}
	return b, nil
}

func (r *Repository) guestIDs(ctx context.Context, bookingID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx, `select guest_id from booking_guests where booking_id=$1 order by guest_id`, bookingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []uuid.UUID{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type bookingScanner interface {
	Scan(dest ...any) error
}

func scanBooking(row bookingScanner, b *storedBooking) error {
	return row.Scan(&b.ID, &b.RoomID, &b.CheckInDate, &b.CheckOutDate, &b.Status, &b.TotalPriceCents, &b.CreatedAt, &b.ExpiresAt)
}

func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
