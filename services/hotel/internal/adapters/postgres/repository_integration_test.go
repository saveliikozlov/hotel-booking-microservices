//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/migrate"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestRepositoryDuplicateRoomNumberReturnsDuplicate(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	hotelID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	hotel, err := app.NewHotel(hotelID, "Grand Kyiv Hotel", "Khreshchatyk Street 1", "Kyiv", 5, "Central hotel")
	if err != nil {
		t.Fatalf("NewHotel: %v", err)
	}
	if _, err := repo.CreateHotel(ctx, hotel); err != nil {
		t.Fatalf("CreateHotel: %v", err)
	}

	existingRoom, err := app.NewRoom(uuid.Nil, hotelID, "101", "Single", 600000, 1)
	if err != nil {
		t.Fatalf("NewRoom existing: %v", err)
	}
	if _, err := repo.CreateRoom(ctx, existingRoom); err != nil {
		t.Fatalf("CreateRoom existing: %v", err)
	}

	room, err := app.NewRoom(uuid.Nil, hotelID, "101", "Single", 600000, 1)
	if err != nil {
		t.Fatalf("NewRoom: %v", err)
	}

	_, err = repo.CreateRoom(ctx, room)

	if !errors.Is(err, app.ErrDuplicate) {
		t.Fatalf("CreateRoom error = %v, want ErrDuplicate", err)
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
