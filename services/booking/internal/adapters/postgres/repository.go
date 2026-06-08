package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"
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
	// Paginate on distinct bookings first, then join guests, so LIMIT applies
	// to booking rows — not to the cartesian product with booking_guests.
	rows, err := r.db.Query(ctx, `
		with page as (
			select id, room_id, check_in_date, check_out_date, status, total_price_cents, created_at, expires_at
			from bookings
			order by created_at desc, id
			limit $1 offset $2
		)
		select p.id, p.room_id, p.check_in_date, p.check_out_date, p.status, p.total_price_cents, p.created_at, p.expires_at, bg.guest_id
		from page p
		left join booking_guests bg on bg.booking_id = p.id
		order by p.created_at desc, p.id, bg.guest_id`, page.Limit, page.Offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var order []uuid.UUID
	stored := map[uuid.UUID]*app.StoredBooking{}

	for rows.Next() {
		var b app.StoredBooking
		var guestID *uuid.UUID
		if err := rows.Scan(&b.ID, &b.RoomID, &b.CheckInDate, &b.CheckOutDate, &b.Status, &b.TotalPriceCents, &b.CreatedAt, &b.ExpiresAt, &guestID); err != nil {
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

func (r *Repository) HasActiveOverlap(ctx context.Context, roomID uuid.UUID, checkIn, checkOut, now time.Time) (bool, error) {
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

func (r *Repository) CreatePending(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, now time.Time) (app.Booking, error) {
	// Truncate to µs so in-memory timestamps match what Postgres stores.
	now = now.Truncate(time.Microsecond)

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return app.Booking{}, err
	}
	defer func() {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			correlation.Logger(ctx).WarnContext(ctx, "rollback create pending transaction", "error", rollbackErr)
		}
	}()

	// Serialize concurrent CreatePending calls for the same room so the
	// overlap check + insert cannot race. Rooms are owned by hotel-service,
	// so booking-service uses a transaction-scoped advisory lock.
	if _, err = tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext($1))`, roomID.String()); err != nil {
		return app.Booking{}, err
	}

	var overlap bool
	err = tx.QueryRow(ctx, `
		select exists (
			select 1 from bookings
			where room_id=$1
			  and check_in_date < $3
			  and check_out_date > $2
			  and (status = 'Confirmed' or (status = 'Pending' and expires_at > $4))
		)`, roomID, checkIn, checkOut, now).Scan(&overlap)
	if err != nil {
		return app.Booking{}, err
	}
	if overlap {
		return app.Booking{}, app.ErrConflict
	}

	id := uuid.New()
	expiresAt := now.Add(app.PendingBookingTTL)
	_, err = tx.Exec(ctx, `
		insert into bookings (id, room_id, check_in_date, check_out_date, status, total_price_cents, created_at, expires_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8)`,
		id, roomID, checkIn, checkOut, app.StatusPending, totalPriceCents, now, expiresAt)
	if err != nil {
		return app.Booking{}, err
	}
	guestIDsCopy := make([]uuid.UUID, len(guestIDs))
	for i, guestID := range guestIDs {
		_, err = tx.Exec(ctx, `insert into booking_guests (id, booking_id, guest_id) values ($1,$2,$3)`, uuid.New(), id, guestID)
		if err != nil {
			return app.Booking{}, err
		}
		guestIDsCopy[i] = guestID
	}
	payload, err := bookingCreatedPayload(id, roomID, checkIn, checkOut, totalPriceCents, guestIDsCopy, now)
	if err != nil {
		return app.Booking{}, err
	}
	if _, err = tx.Exec(ctx, `
		insert into outbox (id, event_type, payload, created_at, traceparent, correlation_id)
		values ($1, $2, $3::jsonb, $4, $5, $6)`,
		uuid.New(), contract.EventType, payload, now, traceparentFromContext(ctx), nullableString(correlation.IDFromContext(ctx))); err != nil {
		return app.Booking{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return app.Booking{}, err
	}
	stored := app.StoredBooking{
		ID:              id,
		RoomID:          roomID,
		CheckInDate:     checkIn,
		CheckOutDate:    checkOut,
		Status:          app.StatusPending,
		TotalPriceCents: totalPriceCents,
		CreatedAt:       now,
		ExpiresAt:       expiresAt,
		GuestIDs:        guestIDsCopy,
	}
	return stored.Public(), nil
}

func bookingCreatedPayload(id, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, createdAt time.Time) ([]byte, error) {
	guestTexts := make([]string, len(guestIDs))
	for i, guestID := range guestIDs {
		guestTexts[i] = guestID.String()
	}
	return json.Marshal(contract.BookingCreated{
		BookingID:       id.String(),
		RoomID:          roomID.String(),
		GuestIDs:        guestTexts,
		CheckInDate:     daterange.Format(checkIn),
		CheckOutDate:    daterange.Format(checkOut),
		Status:          string(app.StatusPending),
		TotalPriceCents: totalPriceCents,
		CreatedAt:       createdAt,
	})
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

// Confirm atomically confirms a pending non-expired booking.
// If the booking was pending but expired, it is transitioned to Expired and ErrExpiredPending is returned.
func (r *Repository) Confirm(ctx context.Context, id uuid.UUID, now time.Time) (app.Booking, error) {
	now = now.Truncate(time.Microsecond)
	var confirmed, expiredCount int64
	err := r.db.QueryRow(ctx, `
		with updated as (
			update bookings
			set status = 'Confirmed'
			where id=$1 and status='Pending' and expires_at > $2
			returning id
		), expired as (
			update bookings set status='Expired'
			where id=$1 and status='Pending' and expires_at <= $2
			  and not exists (select 1 from updated)
			returning id
		)
		select
			(select count(*) from updated),
			(select count(*) from expired)
	`, id, now).Scan(&confirmed, &expiredCount)
	if err != nil {
		return app.Booking{}, err
	}
	if expiredCount > 0 {
		return app.Booking{}, app.ErrExpiredPending
	}
	if confirmed == 0 {
		if _, getErr := r.getStored(ctx, id); getErr != nil {
			return app.Booking{}, getErr
		}
		return app.Booking{}, app.ErrInvalidTransition
	}
	b, err := r.getStored(ctx, id)
	if err != nil {
		return app.Booking{}, err
	}
	b.GuestIDs, err = r.guestIDs(ctx, id)
	if err != nil {
		return app.Booking{}, err
	}
	return b.Public(), nil
}

// Cancel atomically cancels a pending (non-expired) or confirmed booking.
// If the booking was pending but expired, it is transitioned to Expired and ErrExpiredPending is returned.
func (r *Repository) Cancel(ctx context.Context, id uuid.UUID, now time.Time) (app.Booking, error) {
	now = now.Truncate(time.Microsecond)
	var cancelled, expiredCount int64
	err := r.db.QueryRow(ctx, `
		with expired as (
			update bookings set status='Expired'
			where id=$1 and status='Pending' and expires_at <= $2
			returning id
		), cancelled as (
			update bookings set status='Cancelled'
			where id=$1
			  and (status='Confirmed' or (status='Pending' and expires_at > $2))
			  and not exists (select 1 from expired)
			returning id
		)
		select
			(select count(*) from cancelled),
			(select count(*) from expired)
	`, id, now).Scan(&cancelled, &expiredCount)
	if err != nil {
		return app.Booking{}, err
	}
	if expiredCount > 0 {
		return app.Booking{}, app.ErrExpiredPending
	}
	if cancelled == 0 {
		if _, getErr := r.getStored(ctx, id); getErr != nil {
			return app.Booking{}, getErr
		}
		return app.Booking{}, app.ErrInvalidTransition
	}
	b, err := r.getStored(ctx, id)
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
		returning id, room_id, check_in_date, check_out_date, status, total_price_cents, created_at, expires_at`, id).
		Scan(&b.ID, &b.RoomID, &b.CheckInDate, &b.CheckOutDate, &b.Status, &b.TotalPriceCents, &b.CreatedAt, &b.ExpiresAt)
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

// ExpirePending marks expired Pending bookings as Expired. It uses a Postgres
// advisory lock so that when multiple replicas run the cleanup ticker, only one
// performs the update per tick; the others observe lock contention and skip.
// Returns (0, nil) when the lock could not be acquired.
func (r *Repository) ExpirePending(ctx context.Context, now time.Time) (int64, error) {
	conn, err := r.db.Acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Release()

	var acquired bool
	if err := conn.QueryRow(ctx, `select pg_try_advisory_lock($1)`, LockExpirePendingBookings).Scan(&acquired); err != nil {
		return 0, err
	}
	if !acquired {
		return 0, nil
	}
	defer func() {
		if _, unlockErr := conn.Exec(ctx, `select pg_advisory_unlock($1)`, LockExpirePendingBookings); unlockErr != nil {
			correlation.Logger(ctx).WarnContext(ctx, "unlock expire pending advisory lock", "error", unlockErr)
		}
	}()

	tag, err := conn.Exec(ctx, `update bookings set status='Expired' where status='Pending' and expires_at <= $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) getStored(ctx context.Context, id uuid.UUID) (app.StoredBooking, error) {
	var b app.StoredBooking
	row := r.db.QueryRow(ctx, `select id, room_id, check_in_date, check_out_date, status, total_price_cents, created_at, expires_at from bookings where id=$1`, id)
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
	return row.Scan(&b.ID, &b.RoomID, &b.CheckInDate, &b.CheckOutDate, &b.Status, &b.TotalPriceCents, &b.CreatedAt, &b.ExpiresAt)
}

func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
