//go:build integration

package hotel_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"booking/internal/hotel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestRepositoryDuplicateRoomNumberReturnsDuplicate(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := hotel.NewRepository(pool)

	_, err := repo.CreateRoom(ctx, hotel.RoomInput{
		HotelID:            uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		RoomNumber:         "101",
		Type:               "Single",
		PricePerNightCents: 600000,
		MaxGuests:          1,
	})

	if !errors.Is(err, hotel.ErrDuplicate) {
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
