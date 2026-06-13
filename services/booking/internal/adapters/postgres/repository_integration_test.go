//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/migrate"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func TestRepositoryAvailabilityWithRealPostgres(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	checkIn := mustDate(t, "2099-06-01")
	checkOut := mustDate(t, "2099-06-03")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	overlap, err := repo.HasActiveOverlap(ctx, roomID, checkIn, checkOut, now)
	if err != nil {
		t.Fatalf("HasActiveOverlap before create: %v", err)
	}
	if overlap {
		t.Fatal("fresh seeded room should be available")
	}

	created, err := repo.CreatePending(ctx, roomID, checkIn, checkOut, 1600000, []uuid.UUID{guestID}, now)
	if err != nil {
		t.Fatalf("CreatePending: %v", err)
	}
	if created.Status != app.StatusPending {
		t.Fatalf("status = %s, want Pending", created.Status)
	}
	if len(created.GuestIDs) != 1 || created.GuestIDs[0] != guestID {
		t.Fatalf("guest IDs = %v, want [%s]", created.GuestIDs, guestID)
	}

	overlap, err = repo.HasActiveOverlap(ctx, roomID, checkIn, checkOut, now)
	if err != nil {
		t.Fatalf("HasActiveOverlap after pending: %v", err)
	}
	if !overlap {
		t.Fatal("non-expired pending booking should block availability")
	}

	if _, err := repo.ExpirePending(ctx, now.Add(app.PendingBookingTTL+time.Second)); err != nil {
		t.Fatalf("ExpirePending: %v", err)
	}
	overlap, err = repo.HasActiveOverlap(ctx, roomID, checkIn, checkOut, now.Add(app.PendingBookingTTL+time.Second))
	if err != nil {
		t.Fatalf("HasActiveOverlap after expiry: %v", err)
	}
	if overlap {
		t.Fatal("expired pending booking should not block availability")
	}
}

func TestRepositoryLifecycleTransitionsUseDatabasePredicates(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	expired, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-07-01"), mustDate(t, "2099-07-03"), 1600000, []uuid.UUID{guestID}, now.Add(-app.PendingBookingTTL-time.Second))
	if err != nil {
		t.Fatalf("CreatePending expired: %v", err)
	}
	if _, err := repo.Confirm(ctx, expired.ID, now); !errors.Is(err, app.ErrExpiredPending) {
		t.Fatalf("Confirm expired error = %v, want ErrExpiredPending", err)
	}

	fresh, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-08-01"), mustDate(t, "2099-08-03"), 1600000, []uuid.UUID{guestID}, now)
	if err != nil {
		t.Fatalf("CreatePending fresh: %v", err)
	}
	if _, err := repo.Cancel(ctx, fresh.ID, now); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if _, err := repo.Complete(ctx, fresh.ID); !errors.Is(err, app.ErrInvalidTransition) {
		t.Fatalf("Complete cancelled error = %v, want ErrInvalidTransition", err)
	}
}

func TestRepositoryExpiredPendingTransitionsPersistExpired(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	toConfirm, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-09-01"), mustDate(t, "2099-09-03"), 1600000, []uuid.UUID{guestID}, now.Add(-app.PendingBookingTTL-time.Second))
	if err != nil {
		t.Fatalf("CreatePending to confirm: %v", err)
	}
	if _, err := repo.Confirm(ctx, toConfirm.ID, now); !errors.Is(err, app.ErrExpiredPending) {
		t.Fatalf("Confirm expired error = %v, want ErrExpiredPending", err)
	}
	confirmedAfter, err := repo.Get(ctx, toConfirm.ID)
	if err != nil {
		t.Fatalf("Get after confirm: %v", err)
	}
	if confirmedAfter.Status != app.StatusExpired {
		t.Fatalf("status after confirm = %s, want Expired", confirmedAfter.Status)
	}

	toCancel, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-10-01"), mustDate(t, "2099-10-03"), 1600000, []uuid.UUID{guestID}, now.Add(-app.PendingBookingTTL-time.Second))
	if err != nil {
		t.Fatalf("CreatePending to cancel: %v", err)
	}
	if _, err := repo.Cancel(ctx, toCancel.ID, now); !errors.Is(err, app.ErrExpiredPending) {
		t.Fatalf("Cancel expired error = %v, want ErrExpiredPending", err)
	}
	cancelledAfter, err := repo.Get(ctx, toCancel.ID)
	if err != nil {
		t.Fatalf("Get after cancel: %v", err)
	}
	if cancelledAfter.Status != app.StatusExpired {
		t.Fatalf("status after cancel = %s, want Expired", cancelledAfter.Status)
	}
}

func TestRepositoryCreatePendingReturnsAllFields(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guest1 := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	guest2 := uuid.MustParse("44444444-4444-4444-4444-444444444444")
	checkIn := mustDate(t, "2099-01-10")
	checkOut := mustDate(t, "2099-01-13")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)
	totalCents := 4800000

	b, err := repo.CreatePending(ctx, roomID, checkIn, checkOut, totalCents, []uuid.UUID{guest1, guest2}, now)
	if err != nil {
		t.Fatalf("CreatePending: %v", err)
	}

	if b.ID == uuid.Nil {
		t.Error("ID is nil")
	}
	if b.RoomID != roomID {
		t.Errorf("RoomID = %s, want %s", b.RoomID, roomID)
	}
	if b.CheckInDate != "2099-01-10" {
		t.Errorf("CheckInDate = %s, want 2099-01-10", b.CheckInDate)
	}
	if b.CheckOutDate != "2099-01-13" {
		t.Errorf("CheckOutDate = %s, want 2099-01-13", b.CheckOutDate)
	}
	if b.Status != app.StatusPending {
		t.Errorf("Status = %s, want Pending", b.Status)
	}
	if b.TotalPriceCents != totalCents {
		t.Errorf("TotalPriceCents = %d, want %d", b.TotalPriceCents, totalCents)
	}
	if !b.CreatedAt.Equal(now) {
		t.Errorf("CreatedAt = %v, want %v", b.CreatedAt, now)
	}
	if b.ExpiresAt == nil {
		t.Error("ExpiresAt is nil for pending booking")
	} else if want := now.Add(app.PendingBookingTTL); !b.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v", b.ExpiresAt, want)
	}
	if len(b.GuestIDs) != 2 {
		t.Fatalf("len(GuestIDs) = %d, want 2", len(b.GuestIDs))
	}
}

func TestRepositoryCreatePendingWritesOutboxEventInSameTransaction(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guest1 := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	guest2 := uuid.MustParse("44444444-4444-4444-4444-444444444444")
	checkIn := mustDate(t, "2099-01-10")
	checkOut := mustDate(t, "2099-01-13")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)
	correlationID := "corr-booking-created"
	traceID := trace.TraceID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16}
	spanID := trace.SpanID{0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28}
	spanContext := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	})
	ctx = trace.ContextWithSpanContext(correlation.WithID(ctx, correlationID), spanContext)

	created, err := repo.CreatePending(ctx, roomID, checkIn, checkOut, 4800000, []uuid.UUID{guest1, guest2}, now)
	if err != nil {
		t.Fatalf("CreatePending: %v", err)
	}

	var eventType string
	var payloadRaw []byte
	var publishedAt *time.Time
	var retryCount int
	var traceparent *string
	var storedCorrelationID *string
	err = pool.QueryRow(ctx, `
		select event_type, payload, published_at, retry_count, traceparent, correlation_id
		from outbox
		where payload->>'bookingId' = $1`, created.ID.String()).
		Scan(&eventType, &payloadRaw, &publishedAt, &retryCount, &traceparent, &storedCorrelationID)
	if err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if eventType != contract.EventType {
		t.Errorf("event_type = %q, want %q", eventType, contract.EventType)
	}
	if publishedAt != nil {
		t.Errorf("published_at = %v, want nil", *publishedAt)
	}
	if retryCount != 0 {
		t.Errorf("retry_count = %d, want 0", retryCount)
	}
	if traceparent == nil {
		t.Fatal("traceparent is nil")
	}
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	if *traceparent != carrier.Get(contract.HeaderTraceparent) {
		t.Errorf("traceparent = %q, want %q", *traceparent, carrier.Get(contract.HeaderTraceparent))
	}
	if storedCorrelationID == nil || *storedCorrelationID != correlationID {
		t.Fatalf("correlation_id = %v, want %q", storedCorrelationID, correlationID)
	}

	var payload contract.BookingCreated
	if err := json.Unmarshal(payloadRaw, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.BookingID != created.ID.String() {
		t.Errorf("payload.BookingID = %q, want %q", payload.BookingID, created.ID.String())
	}
	if payload.RoomID != roomID.String() {
		t.Errorf("payload.RoomID = %q, want %q", payload.RoomID, roomID.String())
	}
	if payload.Status != string(app.StatusPending) {
		t.Errorf("payload.Status = %q, want %q", payload.Status, app.StatusPending)
	}
	if payload.TotalPriceCents != created.TotalPriceCents {
		t.Errorf("payload.TotalPriceCents = %d, want %d", payload.TotalPriceCents, created.TotalPriceCents)
	}
	if !payload.CreatedAt.Equal(now) {
		t.Errorf("payload.CreatedAt = %v, want %v", payload.CreatedAt, now)
	}
	if len(payload.GuestIDs) != 2 || payload.GuestIDs[0] != guest1.String() || payload.GuestIDs[1] != guest2.String() {
		t.Errorf("payload.GuestIDs = %v, want [%s %s]", payload.GuestIDs, guest1, guest2)
	}
}

func TestRepositoryCreatePendingConflictDoesNotWriteOutboxEvent(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	checkIn := mustDate(t, "2099-01-10")
	checkOut := mustDate(t, "2099-01-13")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	if _, err := repo.CreatePending(ctx, roomID, checkIn, checkOut, 4800000, []uuid.UUID{guestID}, now); err != nil {
		t.Fatalf("CreatePending first: %v", err)
	}
	if _, err := repo.CreatePending(ctx, roomID, checkIn, checkOut, 4800000, []uuid.UUID{guestID}, now); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("CreatePending conflict error = %v, want ErrConflict", err)
	}

	var count int
	if err := pool.QueryRow(ctx, `select count(*) from outbox`).Scan(&count); err != nil {
		t.Fatalf("count outbox: %v", err)
	}
	if count != 1 {
		t.Fatalf("outbox rows = %d, want 1", count)
	}
}

func TestRepositoryConfirmReturnsAllFields(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	pending, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-02-01"), mustDate(t, "2099-02-04"), 2400000, []uuid.UUID{guestID}, now)
	if err != nil {
		t.Fatalf("CreatePending: %v", err)
	}

	confirmed, err := repo.Confirm(ctx, pending.ID, now)
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if confirmed.ID != pending.ID {
		t.Errorf("ID = %s, want %s", confirmed.ID, pending.ID)
	}
	if confirmed.Status != app.StatusConfirmed {
		t.Errorf("Status = %s, want Confirmed", confirmed.Status)
	}
	if confirmed.ExpiresAt != nil {
		t.Error("ExpiresAt should be nil for confirmed booking")
	}
	if len(confirmed.GuestIDs) != 1 || confirmed.GuestIDs[0] != guestID {
		t.Errorf("GuestIDs = %v, want [%s]", confirmed.GuestIDs, guestID)
	}
}

func TestRepositoryCancelReturnsAllFields(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	pending, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-03-01"), mustDate(t, "2099-03-04"), 2400000, []uuid.UUID{guestID}, now)
	if err != nil {
		t.Fatalf("CreatePending: %v", err)
	}

	cancelled, err := repo.Cancel(ctx, pending.ID, now)
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if cancelled.Status != app.StatusCancelled {
		t.Errorf("Status = %s, want Cancelled", cancelled.Status)
	}
	if len(cancelled.GuestIDs) != 1 || cancelled.GuestIDs[0] != guestID {
		t.Errorf("GuestIDs = %v, want [%s]", cancelled.GuestIDs, guestID)
	}
}

func TestRepositoryCompleteReturnsAllFields(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	pending, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-04-01"), mustDate(t, "2099-04-04"), 2400000, []uuid.UUID{guestID}, now)
	if err != nil {
		t.Fatalf("CreatePending: %v", err)
	}
	if _, err := repo.Confirm(ctx, pending.ID, now); err != nil {
		t.Fatalf("Confirm: %v", err)
	}

	completed, err := repo.Complete(ctx, pending.ID)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if completed.Status != app.StatusCompleted {
		t.Errorf("Status = %s, want Completed", completed.Status)
	}
	if len(completed.GuestIDs) != 1 || completed.GuestIDs[0] != guestID {
		t.Errorf("GuestIDs = %v, want [%s]", completed.GuestIDs, guestID)
	}
}

func TestRepositoryListPaginatesOnDistinctBookings(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guest1 := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	guest2 := uuid.MustParse("44444444-4444-4444-4444-444444444444")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	// Create 2 bookings; the second has 2 guests.
	_, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-05-01"), mustDate(t, "2099-05-03"), 1600000, []uuid.UUID{guest1}, now)
	if err != nil {
		t.Fatalf("CreatePending first: %v", err)
	}
	_, err = repo.CreatePending(ctx, roomID, mustDate(t, "2099-05-10"), mustDate(t, "2099-05-13"), 4800000, []uuid.UUID{guest1, guest2}, now.Add(time.Second))
	if err != nil {
		t.Fatalf("CreatePending second: %v", err)
	}

	// Request page of 1 — must return exactly 1 booking with its full guest list intact.
	page := pagination.Page{Limit: 1, Offset: 0}
	bookings, err := repo.List(ctx, page)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(bookings) != 1 {
		t.Fatalf("len(bookings) = %d, want 1", len(bookings))
	}
	// Most recent booking (the 2-guest one) should be first.
	if len(bookings[0].GuestIDs) != 2 {
		t.Errorf("page-1 booking has %d guests, want 2 (full guest list must not be truncated)", len(bookings[0].GuestIDs))
	}
}

func TestRepositoryExpiresAtNotNullConstraint(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)

	id := uuid.New()
	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	_, err := pool.Exec(ctx,
		`insert into bookings (id, room_id, check_in_date, check_out_date, status, total_price_cents, created_at)
		 values ($1, $2, '2099-06-01', '2099-06-03', 'Pending', 1000, now())`,
		id, roomID)
	if err == nil {
		t.Fatal("expected NOT NULL constraint violation, got nil")
	}
}

func TestRepositoryCreatePendingSerializesOverlappingCreatesForSameRoom(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	checkIn := mustDate(t, "2099-12-01")
	checkOut := mustDate(t, "2099-12-03")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	const attempts = 2
	start := make(chan struct{})
	errs := make(chan error, attempts)
	var wg sync.WaitGroup
	wg.Add(attempts)

	for range attempts {
		go func() {
			defer wg.Done()
			<-start
			_, err := repo.CreatePending(ctx, roomID, checkIn, checkOut, 1600000, []uuid.UUID{guestID}, now)
			errs <- err
		}()
	}

	close(start)
	wg.Wait()
	close(errs)

	var created, conflicts int
	for err := range errs {
		switch {
		case err == nil:
			created++
		case errors.Is(err, app.ErrConflict):
			conflicts++
		default:
			t.Fatalf("CreatePending concurrent error = %v, want nil or ErrConflict", err)
		}
	}
	if created != 1 || conflicts != 1 {
		t.Fatalf("created=%d conflicts=%d, want created=1 conflicts=1", created, conflicts)
	}
}

func postgresPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	container, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("booking"),
		tcpostgres.WithUsername("booking"),
		tcpostgres.WithPassword("booking"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
		),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() {
		_ = container.Terminate(context.Background())
	})

	connString, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}

	if err := migrate.Run(connString); err != nil {
		t.Fatalf("apply migration: %v", err)
	}
	return pool
}

func mustDate(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := daterange.Parse(value)
	if err != nil {
		t.Fatalf("parse date: %v", err)
	}
	return parsed
}
