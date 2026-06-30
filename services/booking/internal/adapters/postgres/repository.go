package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) List(ctx context.Context, page pagination.Page) ([]app.Booking, error) {
	return r.list(ctx, "", page)
}

func (r *Repository) ListByOwner(ctx context.Context, ownerSubject string, page pagination.Page) ([]app.Booking, error) {
	return r.list(ctx, ownerSubject, page)
}

func (r *Repository) list(ctx context.Context, ownerSubject string, page pagination.Page) ([]app.Booking, error) {
	// Paginate on distinct bookings first, then join guests, so LIMIT applies
	// to booking rows — not to the cartesian product with booking_guests.
	rows, err := r.db.Query(ctx, `
		with page as (
			select id, owner_subject, room_id, check_in_date, check_out_date, status, total_price_cents, created_at
			from bookings
			where ($3 = '' or owner_subject = $3)
			order by created_at desc, id
			limit $1 offset $2
		)
		select p.id, p.owner_subject, p.room_id, p.check_in_date, p.check_out_date, p.status, p.total_price_cents, p.created_at, bg.guest_id
		from page p
		left join booking_guests bg on bg.booking_id = p.id
		order by p.created_at desc, p.id, bg.guest_id`, page.Limit, page.Offset, ownerSubject)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var order []uuid.UUID
	stored := map[uuid.UUID]*app.StoredBooking{}

	for rows.Next() {
		var b app.StoredBooking
		var guestID *uuid.UUID
		if err := rows.Scan(&b.ID, &b.OwnerSubject, &b.RoomID, &b.CheckInDate, &b.CheckOutDate, &b.Status, &b.TotalPriceCents, &b.CreatedAt, &guestID); err != nil {
			return nil, err
		}
		if _, seen := stored[b.ID]; !seen {
			stored[b.ID] = new(b)
			order = append(order, b.ID)
		}
		if guestID != nil {
			stored[b.ID].GuestIDs = append(stored[b.ID].GuestIDs, *guestID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	bookings := make([]app.Booking, 0, len(order))
	for _, id := range order {
		bookings = append(bookings, stored[id].Public())
	}
	return bookings, nil
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (app.Booking, error) {
	b, err := r.getStored(ctx, id)
	if err != nil {
		return app.Booking{}, err
	}
	guestIDs, err := r.guestIDs(ctx, id)
	if err != nil {
		return app.Booking{}, err
	}
	b.GuestIDs = guestIDs
	return b.Public(), nil
}

func (r *Repository) HasActiveOverlap(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `
		select exists (
			select 1 from bookings
			where room_id=$1
			  and check_in_date < $3
			  and check_out_date > $2
			  and status in ('Pending', 'Confirmed')
		)`, roomID, checkIn, checkOut).Scan(&exists)
	return exists, err
}

func traceparentFromContext(ctx context.Context) *string {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return nil
	}
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	return nullableString(carrier.Get(contract.HeaderTraceparent))
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (r *Repository) Cancel(ctx context.Context, id uuid.UUID, _ time.Time) (app.Booking, error) {
	var b app.StoredBooking
	err := r.db.QueryRow(ctx, `
		update bookings
		set status='Cancelled'
		where id=$1 and status in ('Pending', 'Confirmed')
		returning id, owner_subject, room_id, check_in_date, check_out_date, status, total_price_cents, created_at`, id).
		Scan(&b.ID, &b.OwnerSubject, &b.RoomID, &b.CheckInDate, &b.CheckOutDate, &b.Status, &b.TotalPriceCents, &b.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, getErr := r.getStored(ctx, id); getErr != nil {
			return app.Booking{}, getErr
		}
		return app.Booking{}, app.ErrInvalidTransition
	}
	if err != nil {
		return app.Booking{}, err
	}
	b.GuestIDs, err = r.guestIDs(ctx, id)
	if err != nil {
		return app.Booking{}, err
	}
	return b.Public(), nil
}

func (r *Repository) Complete(ctx context.Context, id uuid.UUID) (app.Booking, error) {
	var b app.StoredBooking
	err := r.db.QueryRow(ctx, `
		update bookings
		set status='Completed'
		where id=$1 and status='Confirmed'
		returning id, owner_subject, room_id, check_in_date, check_out_date, status, total_price_cents, created_at`, id).
		Scan(&b.ID, &b.OwnerSubject, &b.RoomID, &b.CheckInDate, &b.CheckOutDate, &b.Status, &b.TotalPriceCents, &b.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, getErr := r.getStored(ctx, id); getErr != nil {
			return app.Booking{}, getErr
		}
		return app.Booking{}, app.ErrInvalidTransition
	}
	if err != nil {
		return app.Booking{}, err
	}
	b.GuestIDs, err = r.guestIDs(ctx, id)
	if err != nil {
		return app.Booking{}, err
	}
	return b.Public(), nil
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `delete from bookings where id=$1`, id)
	if isFKViolation(err) {
		return app.ErrReferenced
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return app.ErrNotFound
	}
	return nil
}

func (r *Repository) getStored(ctx context.Context, id uuid.UUID) (app.StoredBooking, error) {
	var b app.StoredBooking
	row := r.db.QueryRow(ctx, `select id, owner_subject, room_id, check_in_date, check_out_date, status, total_price_cents, created_at from bookings where id=$1`, id)
	if err := scanBooking(row, &b); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return app.StoredBooking{}, app.ErrNotFound
		}
		return app.StoredBooking{}, err
	}
	return b, nil
}

func (r *Repository) guestIDs(ctx context.Context, bookingID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx, `select guest_id from booking_guests where booking_id=$1 order by guest_id`, bookingID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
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

func scanBooking(row bookingScanner, b *app.StoredBooking) error {
	return row.Scan(&b.ID, &b.OwnerSubject, &b.RoomID, &b.CheckInDate, &b.CheckOutDate, &b.Status, &b.TotalPriceCents, &b.CreatedAt)
}

func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
