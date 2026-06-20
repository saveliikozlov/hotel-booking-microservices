//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/migrate"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestValidateGuestsWritesSuccessReplyToOutbox(t *testing.T) {
	ctx := context.Background()
	pool := guestPostgresPool(t, ctx)
	repo := postgres.NewRepository(pool)
	bookingID := uuid.New()
	guestID := uuid.New()
	if _, err := pool.Exec(ctx, `insert into guests (id, first_name, last_name, email, phone) values ($1,'A','Guest',$2,'1')`, guestID, guestID.String()+"@example.com"); err != nil {
		t.Fatalf("seed guest: %v", err)
	}

	if err := repo.ValidateGuests(ctx, app.ValidateGuestsCommand{MessageID: uuid.New(), BookingID: bookingID, GuestIDs: []uuid.UUID{guestID}}); err != nil {
		t.Fatalf("ValidateGuests: %v", err)
	}

	var eventType string
	var payloadRaw []byte
	if err := pool.QueryRow(ctx, `select event_type, payload from outbox where payload->>'bookingId'=$1`, bookingID.String()).Scan(&eventType, &payloadRaw); err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if eventType != contract.EventGuestsValidated {
		t.Fatalf("event type = %q, want %q", eventType, contract.EventGuestsValidated)
	}
	var payload contract.GuestsValidated
	if err := json.Unmarshal(payloadRaw, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.BookingID != bookingID.String() || payload.GuestCount != 1 {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestValidateGuestsWritesMissingGuestReplyToOutbox(t *testing.T) {
	ctx := context.Background()
	pool := guestPostgresPool(t, ctx)
	repo := postgres.NewRepository(pool)
	bookingID := uuid.New()
	missingID := uuid.New()

	if err := repo.ValidateGuests(ctx, app.ValidateGuestsCommand{MessageID: uuid.New(), BookingID: bookingID, GuestIDs: []uuid.UUID{missingID}}); err != nil {
		t.Fatalf("ValidateGuests: %v", err)
	}

	var eventType string
	var payloadRaw []byte
	if err := pool.QueryRow(ctx, `select event_type, payload from outbox where payload->>'bookingId'=$1`, bookingID.String()).Scan(&eventType, &payloadRaw); err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if eventType != contract.EventGuestValidationFailed {
		t.Fatalf("event type = %q, want %q", eventType, contract.EventGuestValidationFailed)
	}
	var payload contract.GuestValidationFailed
	if err := json.Unmarshal(payloadRaw, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if len(payload.MissingGuestIDs) != 1 || payload.MissingGuestIDs[0] != missingID.String() {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestValidateGuestsIsIdempotentOnRedelivery(t *testing.T) {
	ctx := context.Background()
	pool := guestPostgresPool(t, ctx)
	repo := postgres.NewRepository(pool)
	bookingID := uuid.New()
	guestID := uuid.New()
	messageID := uuid.New()
	if _, err := pool.Exec(ctx, `insert into guests (id, first_name, last_name, email, phone) values ($1,'A','Guest',$2,'1')`, guestID, guestID.String()+"@example.com"); err != nil {
		t.Fatalf("seed guest: %v", err)
	}

	command := app.ValidateGuestsCommand{MessageID: messageID, BookingID: bookingID, GuestIDs: []uuid.UUID{guestID}}
	if err := repo.ValidateGuests(ctx, command); err != nil {
		t.Fatalf("ValidateGuests first: %v", err)
	}
	if err := repo.ValidateGuests(ctx, command); err != nil {
		t.Fatalf("ValidateGuests redelivery: %v", err)
	}

	var replies int
	if err := pool.QueryRow(ctx, `select count(*) from outbox where payload->>'bookingId'=$1`, bookingID.String()).Scan(&replies); err != nil {
		t.Fatalf("count replies: %v", err)
	}
	if replies != 1 {
		t.Fatalf("outbox replies after redelivery = %d, want 1", replies)
	}
	var processed bool
	if err := pool.QueryRow(ctx, `select exists(select 1 from processed_messages where message_id=$1)`, messageID).Scan(&processed); err != nil {
		t.Fatalf("query processed: %v", err)
	}
	if !processed {
		t.Fatal("message not recorded in processed_messages")
	}
}

func guestPostgresPool(t *testing.T, ctx context.Context) *pgxpool.Pool {
	t.Helper()
	container, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("guest"),
		tcpostgres.WithUsername("guest"),
		tcpostgres.WithPassword("guest"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2)),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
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
