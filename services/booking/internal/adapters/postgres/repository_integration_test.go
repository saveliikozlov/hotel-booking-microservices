//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"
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

func TestRepositoryCreatePendingReturnsNotFoundForMissingRoom(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	missingRoomID := uuid.MustParse("ffffffff-ffff-ffff-ffff-ffffffffffff")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	_, err := repo.CreatePending(ctx, missingRoomID, mustDate(t, "2099-11-01"), mustDate(t, "2099-11-03"), 1600000, []uuid.UUID{guestID}, now)
	if !errors.Is(err, app.ErrNotFound) {
		t.Fatalf("CreatePending missing room error = %v, want ErrNotFound", err)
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
		testcontainers.WithWaitStrategy(wait.ForListeningPort("5432/tcp")),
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

	migrationSQL, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "migrations", "000001_init.up.sql"))
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if _, err := pool.Exec(ctx, string(migrationSQL)); err != nil {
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
