//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"github.com/google/uuid"
)

func TestRepositoryCreatePendingSagaWritesSagaAndValidateGuestsOutbox(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	created, err := repo.CreatePendingSaga(ctx, "owner-sub", roomID, mustDate(t, "2099-06-01"), mustDate(t, "2099-06-03"), 20000, []uuid.UUID{guestID}, false, now)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}
	if created.Status != app.StatusPending {
		t.Fatalf("status = %s, want Pending", created.Status)
	}

	var sagaState string
	if err := pool.QueryRow(ctx, `select state from booking_sagas where booking_id=$1`, created.ID).Scan(&sagaState); err != nil {
		t.Fatalf("query saga: %v", err)
	}
	if sagaState != string(app.SagaValidatingGuests) {
		t.Fatalf("saga state = %s, want ValidatingGuests", sagaState)
	}

	var eventType, exchange, routingKey string
	var payloadRaw []byte
	if err := pool.QueryRow(ctx, `select event_type, exchange, routing_key, payload from outbox where payload->>'bookingId' = $1`, created.ID.String()).
		Scan(&eventType, &exchange, &routingKey, &payloadRaw); err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if eventType != contract.EventValidateGuests || routingKey != contract.EventValidateGuests || exchange != contract.SagaExchange {
		t.Fatalf("outbox routing = %s / %s / %s", exchange, routingKey, eventType)
	}
	var payload contract.ValidateGuests
	if err := json.Unmarshal(payloadRaw, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if payload.BookingID != created.ID.String() || len(payload.GuestIDs) != 1 || payload.GuestIDs[0] != guestID.String() {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestRepositoryAdvanceDrivesSagaToCompleted(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	created, err := repo.CreatePendingSaga(ctx, "owner-sub", roomID, mustDate(t, "2099-06-10"), mustDate(t, "2099-06-12"), 20000, []uuid.UUID{guestID}, false, now)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}

	_, err = repo.Advance(ctx, uuid.New(), contract.EventGuestsValidated, created.ID, func(s app.Saga, b app.Booking) (app.SagaStep, bool, error) {
		if s.State != app.SagaValidatingGuests {
			t.Fatalf("state = %s, want ValidatingGuests", s.State)
		}
		return app.SagaStep{
			NextState: app.SagaReservingRoom,
			Outbox: []app.OutboxCommand{{
				EventType: contract.EventReserveRoom, Exchange: contract.SagaExchange,
				RoutingKey: contract.EventReserveRoom, Payload: []byte(`{"bookingId":"x"}`),
			}},
		}, true, nil
	})
	if err != nil {
		t.Fatalf("Advance guests: %v", err)
	}

	reservationID := uuid.New()
	_, err = repo.Advance(ctx, uuid.New(), contract.EventRoomReserved, created.ID, func(s app.Saga, b app.Booking) (app.SagaStep, bool, error) {
		if s.State != app.SagaReservingRoom {
			t.Fatalf("state = %s, want ReservingRoom", s.State)
		}
		confirmed := app.StatusConfirmed
		return app.SagaStep{
			NextState:     app.SagaSendingNotification,
			ReservationID: &reservationID,
			BookingStatus: &confirmed,
			Outbox: []app.OutboxCommand{{
				EventType: contract.EventBookingConfirmed, Exchange: contract.SagaExchange,
				RoutingKey: contract.EventBookingConfirmed, Payload: []byte(`{"bookingId":"x"}`),
			}},
		}, true, nil
	})
	if err != nil {
		t.Fatalf("Advance room: %v", err)
	}

	booking, view, err := repo.GetWithSaga(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetWithSaga: %v", err)
	}
	if booking.Status != app.StatusConfirmed {
		t.Fatalf("booking status = %s, want Confirmed", booking.Status)
	}
	if view == nil || view.State != app.SagaSendingNotification {
		t.Fatalf("saga view = %+v", view)
	}
	var storedRes *uuid.UUID
	if err := pool.QueryRow(ctx, `select reservation_id from booking_sagas where booking_id=$1`, created.ID).Scan(&storedRes); err != nil {
		t.Fatalf("query reservation: %v", err)
	}
	if storedRes == nil || *storedRes != reservationID {
		t.Fatalf("reservation_id = %v, want %v", storedRes, reservationID)
	}

	_, err = repo.Advance(ctx, uuid.New(), contract.EventNotificationSent, created.ID, func(s app.Saga, b app.Booking) (app.SagaStep, bool, error) {
		if s.State != app.SagaSendingNotification {
			t.Fatalf("state = %s, want SendingNotification", s.State)
		}
		return app.SagaStep{NextState: app.SagaCompleted}, true, nil
	})
	if err != nil {
		t.Fatalf("Advance notif: %v", err)
	}

	var versionBefore int
	if err := pool.QueryRow(ctx, `select version from booking_sagas where booking_id=$1`, created.ID).Scan(&versionBefore); err != nil {
		t.Fatalf("query version: %v", err)
	}
	_, err = repo.Advance(ctx, uuid.New(), contract.EventNotificationSent, created.ID, func(s app.Saga, b app.Booking) (app.SagaStep, bool, error) {
		return app.SagaStep{}, false, nil
	})
	if err != nil {
		t.Fatalf("Advance skip: %v", err)
	}
	var versionAfter int
	var stateAfter string
	if err := pool.QueryRow(ctx, `select version, state from booking_sagas where booking_id=$1`, created.ID).Scan(&versionAfter, &stateAfter); err != nil {
		t.Fatalf("query version after: %v", err)
	}
	if versionAfter != versionBefore {
		t.Fatalf("version changed on no-op: before=%d after=%d", versionBefore, versionAfter)
	}
	if stateAfter != string(app.SagaCompleted) {
		t.Fatalf("state after no-op = %s, want Completed", stateAfter)
	}
}

func TestRepositoryAdvanceIsIdempotentOnRedelivery(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	created, err := repo.CreatePendingSaga(
		ctx,
		"owner-sub",
		uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2"),
		mustDate(t, "2099-06-20"),
		mustDate(t, "2099-06-22"),
		20000,
		[]uuid.UUID{uuid.MustParse("33333333-3333-3333-3333-333333333333")},
		false,
		time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}

	messageID := uuid.New()
	advance := func() (app.SagaAdvanceResult, error) {
		return repo.Advance(ctx, messageID, contract.EventGuestsValidated, created.ID, func(s app.Saga, b app.Booking) (app.SagaStep, bool, error) {
			cmd, err := json.Marshal(contract.ReserveRoom{BookingID: b.ID.String(), RoomID: b.RoomID.String(), CheckInDate: b.CheckInDate, CheckOutDate: b.CheckOutDate, GuestCount: len(b.GuestIDs)})
			if err != nil {
				return app.SagaStep{}, false, err
			}
			return app.SagaStep{
				NextState: app.SagaReservingRoom,
				Outbox: []app.OutboxCommand{{
					EventType: contract.EventReserveRoom, Exchange: contract.SagaExchange,
					RoutingKey: contract.EventReserveRoom, Payload: cmd,
				}},
			}, true, nil
		})
	}
	first, err := advance()
	if err != nil {
		t.Fatalf("Advance first: %v", err)
	}
	if !first.Advanced || first.Duplicate {
		t.Fatalf("first result = %+v", first)
	}
	second, err := advance()
	if err != nil {
		t.Fatalf("Advance redelivery: %v", err)
	}
	if !second.Duplicate || second.Advanced {
		t.Fatalf("second result = %+v", second)
	}

	var outboxRows, processedRows, version int
	if err := pool.QueryRow(ctx, `select count(*) from outbox where event_type=$1 and payload->>'bookingId'=$2`, contract.EventReserveRoom, created.ID.String()).Scan(&outboxRows); err != nil {
		t.Fatalf("count outbox: %v", err)
	}
	if err := pool.QueryRow(ctx, `select count(*) from processed_messages where message_id=$1`, messageID).Scan(&processedRows); err != nil {
		t.Fatalf("count processed: %v", err)
	}
	if err := pool.QueryRow(ctx, `select version from booking_sagas where booking_id=$1`, created.ID).Scan(&version); err != nil {
		t.Fatalf("query version: %v", err)
	}
	if outboxRows != 1 || processedRows != 1 || version != 1 {
		t.Fatalf("outbox=%d processed=%d version=%d, want 1/1/1", outboxRows, processedRows, version)
	}
}

func TestRepositoryAdvancePersistsCancellationReason(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	roomID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2")
	guestID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)
	created, err := repo.CreatePendingSaga(ctx, "owner-sub", roomID, mustDate(t, "2099-11-01"), mustDate(t, "2099-11-03"), 20000, []uuid.UUID{guestID}, false, now)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}

	reason := "guest_validation_failed: missing guest IDs"
	cancelled := app.StatusCancelled
	_, err = repo.Advance(ctx, uuid.New(), contract.EventGuestValidationFailed, created.ID, func(app.Saga, app.Booking) (app.SagaStep, bool, error) {
		return app.SagaStep{
			NextState:     app.SagaCancelled,
			BookingStatus: &cancelled,
			FailureReason: &reason,
		}, true, nil
	})
	if err != nil {
		t.Fatalf("Advance cancellation: %v", err)
	}

	booking, view, err := repo.GetWithSaga(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetWithSaga: %v", err)
	}
	if booking.Status != app.StatusCancelled {
		t.Fatalf("booking status = %s, want Cancelled", booking.Status)
	}
	if view == nil || view.State != app.SagaCancelled || view.FailureReason == nil || *view.FailureReason != reason {
		t.Fatalf("saga view = %+v", view)
	}
}

func TestForcedConfirmationFailureAtomicallyStartsCompensation(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)
	m, err := app.NewMetrics()
	if err != nil {
		t.Fatalf("NewMetrics: %v", err)
	}
	svc := app.NewService(repo, repo, unusedHotelClient{}, nil, nil, m)

	created, err := repo.CreatePendingSaga(
		ctx,
		"owner-sub",
		uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2"),
		mustDate(t, "2099-12-10"),
		mustDate(t, "2099-12-12"),
		20000,
		[]uuid.UUID{uuid.MustParse("33333333-3333-3333-3333-333333333333")},
		true,
		time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC),
	)
	if err != nil {
		t.Fatalf("CreatePendingSaga: %v", err)
	}
	if err := svc.OnGuestsValidated(ctx, uuid.New(), contract.GuestsValidated{BookingID: created.ID.String(), GuestCount: 1}); err != nil {
		t.Fatalf("OnGuestsValidated: %v", err)
	}

	reservationID := uuid.New()
	if err := svc.OnRoomReserved(ctx, uuid.New(), contract.RoomReserved{BookingID: created.ID.String(), ReservationID: reservationID.String()}); err != nil {
		t.Fatalf("OnRoomReserved: %v", err)
	}

	booking, view, err := repo.GetWithSaga(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetWithSaga: %v", err)
	}
	if booking.Status != app.StatusCancelling {
		t.Fatalf("booking status=%s, want Cancelling", booking.Status)
	}
	if view == nil || view.State != app.SagaCompensating || view.FailureReason == nil || *view.FailureReason != "forced_confirmation_failure" {
		t.Fatalf("saga view=%+v", view)
	}

	var eventType, exchange, routingKey string
	var payloadRaw []byte
	if err := pool.QueryRow(ctx, `
		select event_type, exchange, routing_key, payload
		from outbox
		where event_type=$1 and payload->>'bookingId'=$2`, contract.EventReleaseRoom, created.ID.String()).
		Scan(&eventType, &exchange, &routingKey, &payloadRaw); err != nil {
		t.Fatalf("query ReleaseRoom outbox: %v", err)
	}
	if eventType != contract.EventReleaseRoom || exchange != contract.SagaExchange || routingKey != contract.EventReleaseRoom {
		t.Fatalf("outbox routing=%s/%s/%s", exchange, routingKey, eventType)
	}
	var release contract.ReleaseRoom
	if err := json.Unmarshal(payloadRaw, &release); err != nil {
		t.Fatalf("unmarshal ReleaseRoom: %v", err)
	}
	if release.BookingID != created.ID.String() || release.ReservationID != reservationID.String() || release.Reason != "forced_confirmation_failure" {
		t.Fatalf("release=%+v", release)
	}

	if err := svc.OnRoomReleased(ctx, uuid.New(), contract.RoomReleased{
		BookingID:     created.ID.String(),
		ReservationID: reservationID.String(),
	}); err != nil {
		t.Fatalf("OnRoomReleased: %v", err)
	}

	booking, view, err = repo.GetWithSaga(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetWithSaga after release: %v", err)
	}
	if booking.Status != app.StatusCancelled {
		t.Fatalf("booking status=%s, want Cancelled", booking.Status)
	}
	if view == nil || view.State != app.SagaCancelled || view.FailureReason == nil || *view.FailureReason != "forced_confirmation_failure" {
		t.Fatalf("terminal saga view=%+v", view)
	}
}

type unusedHotelClient struct{}

func (unusedHotelClient) GetRoom(context.Context, uuid.UUID) (app.RoomDetails, error) {
	return app.RoomDetails{}, nil
}
