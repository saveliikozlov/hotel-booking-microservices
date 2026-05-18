//go:build integration

package booking_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"booking/internal/booking"
	"booking/internal/platform/daterange"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestRepositoryAvailabilityWithRealPostgres(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := booking.NewRepository(pool)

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
	if created.Status != booking.StatusPending {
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

	if _, err := repo.ExpirePending(ctx, now.Add(booking.PendingBookingTTL+time.Second)); err != nil {
		t.Fatalf("ExpirePending: %v", err)
	}
	overlap, err = repo.HasActiveOverlap(ctx, roomID, checkIn, checkOut, now.Add(booking.PendingBookingTTL+time.Second))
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
	repo := booking.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	expired, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-07-01"), mustDate(t, "2099-07-03"), 1600000, []uuid.UUID{guestID}, now.Add(-booking.PendingBookingTTL-time.Second))
	if err != nil {
		t.Fatalf("CreatePending expired: %v", err)
	}
	if _, err := repo.Confirm(ctx, expired.ID, now); !errors.Is(err, booking.ErrExpiredPending) {
		t.Fatalf("Confirm expired error = %v, want ErrExpiredPending", err)
	}

	fresh, err := repo.CreatePending(ctx, roomID, mustDate(t, "2099-08-01"), mustDate(t, "2099-08-03"), 1600000, []uuid.UUID{guestID}, now)
	if err != nil {
		t.Fatalf("CreatePending fresh: %v", err)
	}
	if _, err := repo.Cancel(ctx, fresh.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if _, err := repo.Complete(ctx, fresh.ID); !errors.Is(err, booking.ErrInvalidTransition) {
		t.Fatalf("Complete cancelled error = %v, want ErrInvalidTransition", err)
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

	migrationSQL, err := os.ReadFile(filepath.Join("..", "..", "migrations", "000001_init.up.sql"))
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
