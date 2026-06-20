//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/migrate"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestReserveRoomCreatesReservationAndSuccessOutbox(t *testing.T) {
	ctx := context.Background()
	pool := hotelSagaPool(t, ctx)
	repo := postgres.NewRepository(pool)
	roomID := seedSagaRoom(t, ctx, pool, 2)
	bookingID := uuid.New()
	command := app.ReserveRoomCommand{MessageID: uuid.New(), BookingID: bookingID, RoomID: roomID, CheckIn: sagaDate(2099, 6, 1), CheckOut: sagaDate(2099, 6, 3), GuestCount: 2}

	if err := repo.ReserveRoom(ctx, command); err != nil {
		t.Fatalf("ReserveRoom: %v", err)
	}

	var status string
	if err := pool.QueryRow(ctx, `select status from room_reservations where booking_id=$1`, bookingID).Scan(&status); err != nil {
		t.Fatalf("query reservation: %v", err)
	}
	if status != "Reserved" {
		t.Fatalf("status = %q", status)
	}
	assertHotelReply(t, ctx, pool, bookingID, contract.EventRoomReserved)
}

func TestReserveRoomIsIdempotentOnRedelivery(t *testing.T) {
	ctx := context.Background()
	pool := hotelSagaPool(t, ctx)
	repo := postgres.NewRepository(pool)
	roomID := seedSagaRoom(t, ctx, pool, 2)
	bookingID := uuid.New()
	command := app.ReserveRoomCommand{MessageID: uuid.New(), BookingID: bookingID, RoomID: roomID, CheckIn: sagaDate(2099, 6, 1), CheckOut: sagaDate(2099, 6, 3), GuestCount: 2}

	if err := repo.ReserveRoom(ctx, command); err != nil {
		t.Fatalf("ReserveRoom first: %v", err)
	}
	if err := repo.ReserveRoom(ctx, command); err != nil {
		t.Fatalf("ReserveRoom redelivery: %v", err)
	}

	var reservations, replies, processed int
	if err := pool.QueryRow(ctx, `select count(*) from room_reservations where booking_id=$1`, bookingID).Scan(&reservations); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if err := pool.QueryRow(ctx, `select count(*) from outbox where event_type=$1 and payload->>'bookingId'=$2`, contract.EventRoomReserved, bookingID.String()).Scan(&replies); err != nil {
		t.Fatalf("count replies: %v", err)
	}
	if err := pool.QueryRow(ctx, `select count(*) from processed_messages where message_id=$1`, command.MessageID).Scan(&processed); err != nil {
		t.Fatalf("count processed: %v", err)
	}
	if reservations != 1 || replies != 1 || processed != 1 {
		t.Fatalf("reservations=%d replies=%d processed=%d, want 1/1/1", reservations, replies, processed)
	}
}

func TestReserveRoomConcurrentDuplicateCommitsOneSideEffect(t *testing.T) {
	setupCtx := context.Background()
	pool := hotelSagaPool(t, setupCtx)
	repo := postgres.NewRepository(pool)
	roomID := seedSagaRoom(t, setupCtx, pool, 2)
	bookingID := uuid.New()
	command := app.ReserveRoomCommand{MessageID: uuid.New(), BookingID: bookingID, RoomID: roomID, CheckIn: sagaDate(2099, 6, 1), CheckOut: sagaDate(2099, 6, 3), GuestCount: 2}

	// Hold the room lock so the first delivery keeps its message claim open
	// while the duplicate attempts to claim the same message ID.
	blocker, err := pool.Begin(setupCtx)
	if err != nil {
		t.Fatalf("begin room-lock blocker: %v", err)
	}
	defer func() { _ = blocker.Rollback(context.Background()) }()
	if _, err := blocker.Exec(setupCtx, `select pg_advisory_xact_lock(hashtextextended($1::text, 0))`, roomID); err != nil {
		t.Fatalf("lock room for concurrency test: %v", err)
	}

	ctx, cancel := context.WithTimeout(setupCtx, 10*time.Second)
	defer cancel()

	firstDone := make(chan error, 1)
	go func() { firstDone <- repo.ReserveRoom(ctx, command) }()
	waitForPostgresLockWait(t, ctx, pool, "pg_advisory_xact_lock")
	t.Logf("delivery A claimed message_id=%s and is waiting on the room lock", command.MessageID)

	duplicateDone := make(chan error, 1)
	go func() { duplicateDone <- repo.ReserveRoom(ctx, command) }()
	waitForPostgresLockWait(t, ctx, pool, "insert into processed_messages")
	t.Logf("delivery B with the same message_id=%s is waiting on delivery A's atomic claim", command.MessageID)

	if err := blocker.Rollback(ctx); err != nil {
		t.Fatalf("release room-lock blocker: %v", err)
	}
	waitForConcurrentResult(t, ctx, "delivery A", firstDone)
	waitForConcurrentResult(t, ctx, "delivery B", duplicateDone)

	var reservations, replies, processed int
	if err := pool.QueryRow(ctx, `select count(*) from room_reservations where booking_id=$1`, bookingID).Scan(&reservations); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if err := pool.QueryRow(ctx, `select count(*) from outbox where event_type=$1 and payload->>'bookingId'=$2`, contract.EventRoomReserved, bookingID.String()).Scan(&replies); err != nil {
		t.Fatalf("count replies: %v", err)
	}
	if err := pool.QueryRow(ctx, `select count(*) from processed_messages where message_id=$1`, command.MessageID).Scan(&processed); err != nil {
		t.Fatalf("count processed: %v", err)
	}
	if reservations != 1 || replies != 1 || processed != 1 {
		t.Fatalf("reservations=%d replies=%d processed=%d, want 1/1/1", reservations, replies, processed)
	}
	t.Logf("RESULT message_id=%s concurrent_deliveries=2 handler_errors=0 processed_messages=%d reservations=%d outbox_replies=%d", command.MessageID, processed, reservations, replies)
}

func TestConcurrentProcessedMessageConflictReturnsErrNoRows(t *testing.T) {
	setupCtx := context.Background()
	pool := hotelSagaPool(t, setupCtx)
	messageID := uuid.New()

	winnerTx, err := pool.Begin(setupCtx)
	if err != nil {
		t.Fatalf("begin winner transaction: %v", err)
	}
	defer func() { _ = winnerTx.Rollback(context.Background()) }()

	var claimed uuid.UUID
	if err := winnerTx.QueryRow(setupCtx, `
		insert into processed_messages (message_id, message_type)
		values ($1,$2)
		on conflict (message_id) do nothing
		returning message_id`, messageID, contract.EventReserveRoom).Scan(&claimed); err != nil {
		t.Fatalf("winner claim: %v", err)
	}
	if claimed != messageID {
		t.Fatalf("winner claimed message_id=%s, want %s", claimed, messageID)
	}

	ctx, cancel := context.WithTimeout(setupCtx, 10*time.Second)
	defer cancel()
	duplicateDone := make(chan error, 1)
	go func() {
		duplicateTx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			duplicateDone <- beginErr
			return
		}
		defer func() { _ = duplicateTx.Rollback(context.Background()) }()

		var duplicateClaim uuid.UUID
		duplicateDone <- duplicateTx.QueryRow(ctx, `
			insert into processed_messages (message_id, message_type)
			values ($1,$2)
			on conflict (message_id) do nothing
			returning message_id`, messageID, contract.EventReserveRoom).Scan(&duplicateClaim)
	}()

	waitForPostgresLockWait(t, ctx, pool, "insert into processed_messages")
	t.Logf("duplicate transaction is waiting on uncommitted message_id=%s", messageID)
	if err := winnerTx.Commit(ctx); err != nil {
		t.Fatalf("commit winner transaction: %v", err)
	}

	var duplicateErr error
	select {
	case duplicateErr = <-duplicateDone:
	case <-ctx.Done():
		t.Fatalf("timed out waiting for duplicate claim: %v", ctx.Err())
	}
	t.Logf("duplicate QueryRow.Scan returned error_type=%T error=%q errors.Is(err, pgx.ErrNoRows)=%t", duplicateErr, duplicateErr, errors.Is(duplicateErr, pgx.ErrNoRows))
	if !errors.Is(duplicateErr, pgx.ErrNoRows) {
		t.Fatalf("duplicate claim error=%v, want pgx.ErrNoRows", duplicateErr)
	}
}

func TestReserveRoomEmitsFailureForCapacityAndOverlap(t *testing.T) {
	ctx := context.Background()
	pool := hotelSagaPool(t, ctx)
	repo := postgres.NewRepository(pool)
	roomID := seedSagaRoom(t, ctx, pool, 1)

	overCapacityID := uuid.New()
	if err := repo.ReserveRoom(ctx, app.ReserveRoomCommand{MessageID: uuid.New(), BookingID: overCapacityID, RoomID: roomID, CheckIn: sagaDate(2099, 7, 1), CheckOut: sagaDate(2099, 7, 3), GuestCount: 2}); err != nil {
		t.Fatalf("capacity failure: %v", err)
	}
	assertHotelFailureCode(t, ctx, pool, overCapacityID, "CapacityExceeded")

	firstID := uuid.New()
	if err := repo.ReserveRoom(ctx, app.ReserveRoomCommand{MessageID: uuid.New(), BookingID: firstID, RoomID: roomID, CheckIn: sagaDate(2099, 8, 1), CheckOut: sagaDate(2099, 8, 3), GuestCount: 1}); err != nil {
		t.Fatalf("first reservation: %v", err)
	}
	overlapID := uuid.New()
	if err := repo.ReserveRoom(ctx, app.ReserveRoomCommand{MessageID: uuid.New(), BookingID: overlapID, RoomID: roomID, CheckIn: sagaDate(2099, 8, 2), CheckOut: sagaDate(2099, 8, 4), GuestCount: 1}); err != nil {
		t.Fatalf("overlap failure: %v", err)
	}
	assertHotelFailureCode(t, ctx, pool, overlapID, "DatesUnavailable")
}

func TestReleaseRoomReleasesReservationAndEmitsRoomReleased(t *testing.T) {
	ctx := context.Background()
	pool := hotelSagaPool(t, ctx)
	repo := postgres.NewRepository(pool)
	roomID := seedSagaRoom(t, ctx, pool, 2)
	bookingID := uuid.New()

	if err := repo.ReserveRoom(ctx, app.ReserveRoomCommand{MessageID: uuid.New(), BookingID: bookingID, RoomID: roomID, CheckIn: sagaDate(2099, 6, 1), CheckOut: sagaDate(2099, 6, 3), GuestCount: 2}); err != nil {
		t.Fatalf("ReserveRoom: %v", err)
	}
	reservationID := reservationIDFor(t, ctx, pool, bookingID)

	releaseMessageID := uuid.New()
	if err := repo.ReleaseRoom(ctx, app.ReleaseRoomCommand{MessageID: releaseMessageID, BookingID: bookingID, ReservationID: reservationID}); err != nil {
		t.Fatalf("ReleaseRoom: %v", err)
	}

	var status string
	if err := pool.QueryRow(ctx, `select status from room_reservations where booking_id=$1`, bookingID).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if status != "Released" {
		t.Fatalf("status = %q, want Released", status)
	}
	if got := roomReleasedCount(t, ctx, pool, bookingID); got != 1 {
		t.Fatalf("RoomReleased outbox rows = %d, want 1", got)
	}
	var processed bool
	if err := pool.QueryRow(ctx, `select exists(select 1 from processed_messages where message_id=$1)`, releaseMessageID).Scan(&processed); err != nil {
		t.Fatalf("query processed: %v", err)
	}
	if !processed {
		t.Fatal("release message not recorded in processed_messages")
	}
}

func TestReleaseRoomIsIdempotentOnRedelivery(t *testing.T) {
	ctx := context.Background()
	pool := hotelSagaPool(t, ctx)
	repo := postgres.NewRepository(pool)
	roomID := seedSagaRoom(t, ctx, pool, 2)
	bookingID := uuid.New()

	if err := repo.ReserveRoom(ctx, app.ReserveRoomCommand{MessageID: uuid.New(), BookingID: bookingID, RoomID: roomID, CheckIn: sagaDate(2099, 6, 1), CheckOut: sagaDate(2099, 6, 3), GuestCount: 2}); err != nil {
		t.Fatalf("ReserveRoom: %v", err)
	}
	reservationID := reservationIDFor(t, ctx, pool, bookingID)

	release := app.ReleaseRoomCommand{MessageID: uuid.New(), BookingID: bookingID, ReservationID: reservationID}
	if err := repo.ReleaseRoom(ctx, release); err != nil {
		t.Fatalf("ReleaseRoom first: %v", err)
	}
	if err := repo.ReleaseRoom(ctx, release); err != nil {
		t.Fatalf("ReleaseRoom redelivery: %v", err)
	}

	if got := roomReleasedCount(t, ctx, pool, bookingID); got != 1 {
		t.Fatalf("RoomReleased outbox rows after redelivery = %d, want 1 (idempotent)", got)
	}
}

func TestReleaseRoomRejectsMismatchedReservationID(t *testing.T) {
	ctx := context.Background()
	pool := hotelSagaPool(t, ctx)
	repo := postgres.NewRepository(pool)
	roomID := seedSagaRoom(t, ctx, pool, 2)
	bookingID := uuid.New()

	if err := repo.ReserveRoom(ctx, app.ReserveRoomCommand{MessageID: uuid.New(), BookingID: bookingID, RoomID: roomID, CheckIn: sagaDate(2099, 6, 1), CheckOut: sagaDate(2099, 6, 3), GuestCount: 2}); err != nil {
		t.Fatalf("ReserveRoom: %v", err)
	}

	err := repo.ReleaseRoom(ctx, app.ReleaseRoomCommand{MessageID: uuid.New(), BookingID: bookingID, ReservationID: uuid.New()})
	if err == nil {
		t.Fatal("ReleaseRoom accepted mismatched reservation ID")
	}

	var status string
	if err := pool.QueryRow(ctx, `select status from room_reservations where booking_id=$1`, bookingID).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if status != "Reserved" {
		t.Fatalf("status = %q, want Reserved", status)
	}
	if got := roomReleasedCount(t, ctx, pool, bookingID); got != 0 {
		t.Fatalf("RoomReleased outbox rows = %d, want 0", got)
	}
}

func reservationIDFor(t *testing.T, ctx context.Context, pool *pgxpool.Pool, bookingID uuid.UUID) uuid.UUID {
	t.Helper()
	var reservationID uuid.UUID
	if err := pool.QueryRow(ctx, `select id from room_reservations where booking_id=$1`, bookingID).Scan(&reservationID); err != nil {
		t.Fatalf("query reservation id: %v", err)
	}
	return reservationID
}

func roomReleasedCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, bookingID uuid.UUID) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(ctx, `select count(*) from outbox where event_type=$1 and payload->>'bookingId'=$2`, contract.EventRoomReleased, bookingID.String()).Scan(&count); err != nil {
		t.Fatalf("count released: %v", err)
	}
	return count
}

func waitForPostgresLockWait(t *testing.T, ctx context.Context, pool *pgxpool.Pool, queryFragment string) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting int
		if err := pool.QueryRow(ctx, `
			select count(*)
			from pg_stat_activity
			where datname=current_database()
			  and pid <> pg_backend_pid()
			  and wait_event_type='Lock'
			  and query ilike '%' || $1 || '%'`, queryFragment).Scan(&waiting); err != nil {
			t.Fatalf("inspect PostgreSQL lock waits for %q: %v", queryFragment, err)
		}
		if waiting > 0 {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for PostgreSQL lock on query containing %q: %v", queryFragment, ctx.Err())
		case <-ticker.C:
		}
	}
}

func waitForConcurrentResult(t *testing.T, ctx context.Context, delivery string, result <-chan error) {
	t.Helper()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("%s: %v", delivery, err)
		}
	case <-ctx.Done():
		t.Fatalf("timed out waiting for %s: %v", delivery, ctx.Err())
	}
}

func assertHotelReply(t *testing.T, ctx context.Context, pool *pgxpool.Pool, bookingID uuid.UUID, wantType string) []byte {
	t.Helper()
	var eventType string
	var payload []byte
	if err := pool.QueryRow(ctx, `select event_type, payload from outbox where payload->>'bookingId'=$1`, bookingID.String()).Scan(&eventType, &payload); err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if eventType != wantType {
		t.Fatalf("event type = %q, want %q", eventType, wantType)
	}
	return payload
}

func assertHotelFailureCode(t *testing.T, ctx context.Context, pool *pgxpool.Pool, bookingID uuid.UUID, wantCode string) {
	t.Helper()
	payload := assertHotelReply(t, ctx, pool, bookingID, contract.EventRoomReservationFailed)
	var event contract.RoomReservationFailed
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatalf("decode failure: %v", err)
	}
	if event.Code != wantCode {
		t.Fatalf("code = %q, want %q", event.Code, wantCode)
	}
}

func seedSagaRoom(t *testing.T, ctx context.Context, pool *pgxpool.Pool, maxGuests int) uuid.UUID {
	t.Helper()
	hotelID := uuid.New()
	roomID := uuid.New()
	if _, err := pool.Exec(ctx, `insert into hotels (id,name,address,city,star_rating,description) values ($1,'H','A','C',5,'D')`, hotelID); err != nil {
		t.Fatalf("seed hotel: %v", err)
	}
	if _, err := pool.Exec(ctx, `insert into rooms (id,hotel_id,room_number,type,price_per_night_cents,max_guests) values ($1,$2,'101','Double',10000,$3)`, roomID, hotelID, maxGuests); err != nil {
		t.Fatalf("seed room: %v", err)
	}
	return roomID
}

func sagaDate(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func hotelSagaPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	container, err := tcpostgres.Run(ctx, "postgres:17-alpine", tcpostgres.WithDatabase("hotel"), tcpostgres.WithUsername("hotel"), tcpostgres.WithPassword("hotel"), testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)))
	if err != nil {
		t.Fatalf("start postgres: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	connString, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	if err := migrate.Run(connString); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}
