//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/migrate"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestDeliverConfirmationStoresNotificationAndOutboxReply(t *testing.T) {
	ctx := context.Background()
	pool := notificationPool(t, ctx)
	repo := postgres.NewRepository(pool)
	bookingID := uuid.NewString()

	err := repo.DeliverConfirmation(ctx, contract.BookingConfirmed{
		BookingID: bookingID, RoomID: uuid.NewString(), TotalPriceCents: 20000,
	})
	if err != nil {
		t.Fatalf("DeliverConfirmation: %v", err)
	}

	var status string
	if err := pool.QueryRow(ctx, `select status from notifications where booking_id=$1`, bookingID).Scan(&status); err != nil {
		t.Fatalf("query notification: %v", err)
	}
	if status != "Sent" {
		t.Fatalf("status = %q, want Sent", status)
	}
	var eventType string
	if err := pool.QueryRow(ctx, `select event_type from outbox where payload->>'bookingId'=$1`, bookingID).Scan(&eventType); err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if eventType != contract.EventNotificationSent {
		t.Fatalf("event type = %q, want %q", eventType, contract.EventNotificationSent)
	}
}

func notificationPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	container, err := tcpostgres.Run(ctx, "postgres:17-alpine", tcpostgres.WithDatabase("notification"), tcpostgres.WithUsername("notification"), tcpostgres.WithPassword("notification"), testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)))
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
