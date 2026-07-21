//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"github.com/google/uuid"
)

func TestDavidConcurrentSagaTransitionAdvancesExactlyOnce(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	created, err := repo.CreatePendingSaga(
		ctx,
		"david-concurrency-test",
		uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2"),
		mustDate(t, "2099-08-10"),
		mustDate(t, "2099-08-12"),
		20000,
		[]uuid.UUID{uuid.MustParse("33333333-3333-3333-3333-333333333333")},
		false,
		time.Date(2026, 7, 21, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}

	messageID := uuid.New()
	var decideInvocations atomic.Uint32
	decide := func(saga app.Saga, booking app.Booking) (app.SagaStep, bool, error) {
		decideInvocations.Add(1)
		if saga.State != app.SagaValidatingGuests {
			return app.SagaStep{}, false, nil
		}
		payload, err := json.Marshal(contract.ReserveRoom{
			BookingID:    booking.ID.String(),
			RoomID:       booking.RoomID.String(),
			CheckInDate:  booking.CheckInDate,
			CheckOutDate: booking.CheckOutDate,
			GuestCount:   len(booking.GuestIDs),
		})
		if err != nil {
			return app.SagaStep{}, false, err
		}
		return app.SagaStep{
			NextState: app.SagaReservingRoom,
			Outbox: []app.OutboxCommand{{
				EventType:  contract.EventReserveRoom,
				Exchange:   contract.SagaExchange,
				RoutingKey: contract.EventReserveRoom,
				Payload:    payload,
			}},
		}, true, nil
	}

	type outcome struct {
		result app.SagaAdvanceResult
		err    error
	}
	start := make(chan struct{})
	outcomes := make(chan outcome, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for range 2 {
		go func() {
			ready.Done()
			<-start
			result, err := repo.Advance(ctx, messageID, contract.EventGuestsValidated, created.ID, decide)
			outcomes <- outcome{result: result, err: err}
		}()
	}
	ready.Wait()
	close(start)

	got := [2]outcome{<-outcomes, <-outcomes}
	close(outcomes)
	advanced := 0
	duplicates := 0
	for i, outcome := range got {
		if outcome.err != nil {
			t.Fatalf("concurrent Advance %d: %v", i+1, outcome.err)
		}
		if outcome.result.Advanced {
			advanced++
		}
		if outcome.result.Duplicate {
			duplicates++
		}
		if outcome.result.Advanced == outcome.result.Duplicate {
			t.Fatalf("concurrent Advance %d result = %+v, want exactly one of Advanced or Duplicate", i+1, outcome.result)
		}
	}
	if advanced != 1 || duplicates != 1 {
		t.Fatalf("outcomes: advanced=%d duplicate=%d, want 1/1", advanced, duplicates)
	}
	if got := decideInvocations.Load(); got != 1 {
		t.Fatalf("transition decision invoked %d times, want 1", got)
	}

	var state string
	var version int
	if err := pool.QueryRow(ctx, `select state, version from booking_sagas where booking_id=$1`, created.ID).Scan(&state, &version); err != nil {
		t.Fatalf("query final saga: %v", err)
	}
	if state != string(app.SagaReservingRoom) || version != 1 {
		t.Fatalf("final saga state/version = %s/%d, want %s/1", state, version, app.SagaReservingRoom)
	}

	var processedCount int
	if err := pool.QueryRow(ctx, `select count(*) from processed_messages where message_id=$1`, messageID).Scan(&processedCount); err != nil {
		t.Fatalf("count processed message claims: %v", err)
	}
	if processedCount != 1 {
		t.Fatalf("processed message claims = %d, want 1", processedCount)
	}

	var reserveRoomCommands int
	if err := pool.QueryRow(ctx, `
		select count(*)
		from outbox
		where event_type=$1 and payload->>'bookingId'=$2`, contract.EventReserveRoom, created.ID.String()).Scan(&reserveRoomCommands); err != nil {
		t.Fatalf("count reserve-room commands: %v", err)
	}
	if reserveRoomCommands != 1 {
		t.Fatalf("reserve-room outbox commands = %d, want 1", reserveRoomCommands)
	}
}
