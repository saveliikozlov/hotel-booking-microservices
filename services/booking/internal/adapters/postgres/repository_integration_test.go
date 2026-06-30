//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/migrate"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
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

	overlap, err := repo.HasActiveOverlap(ctx, roomID, checkIn, checkOut)
	if err != nil {
		t.Fatalf("HasActiveOverlap before create: %v", err)
	}
	if overlap {
		t.Fatal("fresh seeded room should be available")
	}

	created, err := repo.CreatePendingSaga(ctx, "owner-sub", roomID, checkIn, checkOut, 1600000, []uuid.UUID{guestID}, false, now)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}
	if created.Status != app.StatusPending {
		t.Fatalf("status = %s, want Pending", created.Status)
	}
	if len(created.GuestIDs) != 1 || created.GuestIDs[0] != guestID {
		t.Fatalf("guest IDs = %v, want [%s]", created.GuestIDs, guestID)
	}

	overlap, err = repo.HasActiveOverlap(ctx, roomID, checkIn, checkOut)
	if err != nil {
		t.Fatalf("HasActiveOverlap after pending: %v", err)
	}
	if !overlap {
		t.Fatal("pending booking should block availability")
	}

	if _, err := repo.Cancel(ctx, created.ID, now.Add(24*time.Hour)); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	overlap, err = repo.HasActiveOverlap(ctx, roomID, checkIn, checkOut)
	if err != nil {
		t.Fatalf("HasActiveOverlap after cancel: %v", err)
	}
	if overlap {
		t.Fatal("cancelled booking should not block availability")
	}
}

func TestRepositoryLifecycleTransitionsUseDatabasePredicates(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	pending, err := repo.CreatePendingSaga(ctx, "owner-sub", roomID, mustDate(t, "2099-07-01"), mustDate(t, "2099-07-03"), 1600000, []uuid.UUID{guestID}, false, now.Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}
	if _, err := repo.Cancel(ctx, pending.ID, now); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if _, err := repo.Complete(ctx, pending.ID); !errors.Is(err, app.ErrInvalidTransition) {
		t.Fatalf("Complete cancelled error = %v, want ErrInvalidTransition", err)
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

	b, err := repo.CreatePendingSaga(ctx, "owner-sub", roomID, checkIn, checkOut, totalCents, []uuid.UUID{guest1, guest2}, false, now)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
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
	if len(b.GuestIDs) != 2 {
		t.Fatalf("len(GuestIDs) = %d, want 2", len(b.GuestIDs))
	}
}

func TestRepositoryListByOwnerFiltersBookings(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	aliceBooking, err := repo.CreatePendingSaga(ctx, "alice-sub", roomID, mustDate(t, "2099-02-01"), mustDate(t, "2099-02-03"), 1600000, []uuid.UUID{guestID}, false, now)
	if err != nil {
		t.Fatalf("CreatePendingSaga alice: %v", err)
	}
	otherBooking, err := repo.CreatePendingSaga(ctx, "other-sub", roomID, mustDate(t, "2099-02-10"), mustDate(t, "2099-02-12"), 1600000, []uuid.UUID{guestID}, false, now.Add(time.Second))
	if err != nil {
		t.Fatalf("CreatePendingSaga other: %v", err)
	}

	bookings, err := repo.ListByOwner(ctx, "alice-sub", pagination.Page{Limit: 10})
	if err != nil {
		t.Fatalf("ListByOwner: %v", err)
	}
	if len(bookings) != 1 {
		t.Fatalf("len(bookings) = %d, want 1", len(bookings))
	}
	if bookings[0].ID != aliceBooking.ID {
		t.Fatalf("booking ID = %s, want alice booking %s", bookings[0].ID, aliceBooking.ID)
	}
	if bookings[0].ID == otherBooking.ID {
		t.Fatalf("ListByOwner returned other owner's booking %s", otherBooking.ID)
	}
	if bookings[0].OwnerSubject != "alice-sub" {
		t.Fatalf("OwnerSubject = %q, want alice-sub", bookings[0].OwnerSubject)
	}
}

func TestRepositoryCancelReturnsAllFields(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	pending, err := repo.CreatePendingSaga(ctx, "owner-sub", roomID, mustDate(t, "2099-03-01"), mustDate(t, "2099-03-04"), 2400000, []uuid.UUID{guestID}, false, now)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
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

	pending, err := repo.CreatePendingSaga(ctx, "owner-sub", roomID, mustDate(t, "2099-04-01"), mustDate(t, "2099-04-04"), 2400000, []uuid.UUID{guestID}, false, now)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}
	if _, err := pool.Exec(ctx, `update bookings set status='Confirmed' where id=$1`, pending.ID); err != nil {
		t.Fatalf("mark confirmed: %v", err)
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
	_, err := repo.CreatePendingSaga(ctx, "owner-sub", roomID, mustDate(t, "2099-05-01"), mustDate(t, "2099-05-03"), 1600000, []uuid.UUID{guest1}, false, now)
	if err != nil {
		t.Fatalf("CreatePendingSaga first: %v", err)
	}
	_, err = repo.CreatePendingSaga(ctx, "owner-sub", roomID, mustDate(t, "2099-05-10"), mustDate(t, "2099-05-13"), 4800000, []uuid.UUID{guest1, guest2}, false, now.Add(time.Second))
	if err != nil {
		t.Fatalf("CreatePendingSaga second: %v", err)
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

func TestRepositorySchemaHasNoExpiresAtColumn(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)

	var exists bool
	if err := pool.QueryRow(ctx, `
		select exists (
			select 1
			from information_schema.columns
			where table_schema = 'public'
			  and table_name = 'bookings'
			  and column_name = 'expires_at'
		)`).Scan(&exists); err != nil {
		t.Fatalf("inspect bookings schema: %v", err)
	}
	if exists {
		t.Fatal("bookings.expires_at still exists")
	}
}

func TestRepositorySchemaAllowsCancellingStatus(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	created, err := repo.CreatePendingSaga(
		ctx,
		"owner-sub",
		uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2"),
		mustDate(t, "2099-12-01"),
		mustDate(t, "2099-12-03"),
		20000,
		[]uuid.UUID{uuid.MustParse("33333333-3333-3333-3333-333333333333")},
		false,
		time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}

	if _, err := pool.Exec(ctx, `update bookings set status=$2 where id=$1`, created.ID, app.StatusCancelling); err != nil {
		t.Fatalf("set Cancelling status: %v", err)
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
