package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"github.com/google/uuid"
)

func sampleBooking() Booking {
	return Booking{
		ID:              uuid.New(),
		RoomID:          uuid.New(),
		CheckInDate:     "2026-07-01",
		CheckOutDate:    "2026-07-03",
		TotalPriceCents: 20000,
		GuestIDs:        []uuid.UUID{uuid.New(), uuid.New()},
	}
}

func TestDecideGuestsValidatedAdvancesToReservingRoom(t *testing.T) {
	b := sampleBooking()
	step, ok, err := decideGuestsValidated(Saga{State: SagaValidatingGuests}, b, contract.GuestsValidated{BookingID: b.ID.String(), GuestCount: 2})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if step.NextState != SagaReservingRoom {
		t.Fatalf("next=%v", step.NextState)
	}
	if len(step.Outbox) != 1 || step.Outbox[0].EventType != contract.EventReserveRoom {
		t.Fatalf("outbox=%+v", step.Outbox)
	}
}

func TestDecideGuestsValidatedWrongStateSkips(t *testing.T) {
	_, ok, err := decideGuestsValidated(Saga{State: SagaReservingRoom}, sampleBooking(), contract.GuestsValidated{})
	if err != nil || ok {
		t.Fatalf("expected skip, ok=%v err=%v", ok, err)
	}
}

func TestDecideRoomReservedConfirmsAndEmitsBookingConfirmed(t *testing.T) {
	b := sampleBooking()
	resID := uuid.New()
	step, ok, err := decideRoomReserved(Saga{State: SagaReservingRoom}, b, contract.RoomReserved{BookingID: b.ID.String(), ReservationID: resID.String()})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if step.NextState != SagaSendingNotification {
		t.Fatalf("next=%v", step.NextState)
	}
	if step.BookingStatus == nil || *step.BookingStatus != StatusConfirmed {
		t.Fatalf("booking status=%v", step.BookingStatus)
	}
	if step.ReservationID == nil || *step.ReservationID != resID {
		t.Fatalf("reservation=%v", step.ReservationID)
	}
	if len(step.Outbox) != 1 || step.Outbox[0].EventType != contract.EventBookingConfirmed {
		t.Fatalf("outbox=%+v", step.Outbox)
	}
}

func TestDecideRoomReservedForcedFailureStartsCompensation(t *testing.T) {
	b := sampleBooking()
	resID := uuid.New()
	step, ok, err := decideRoomReserved(
		Saga{State: SagaReservingRoom, ForceConfirmationFailure: true},
		b,
		contract.RoomReserved{BookingID: b.ID.String(), ReservationID: resID.String()},
	)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if step.NextState != SagaCompensating {
		t.Fatalf("next=%v", step.NextState)
	}
	if step.BookingStatus == nil || *step.BookingStatus != StatusCancelling {
		t.Fatalf("booking status=%v", step.BookingStatus)
	}
	if step.ReservationID == nil || *step.ReservationID != resID {
		t.Fatalf("reservation=%v", step.ReservationID)
	}
	if step.FailureReason == nil || *step.FailureReason != "forced_confirmation_failure" {
		t.Fatalf("failure reason=%v", step.FailureReason)
	}
	if len(step.Outbox) != 1 || step.Outbox[0].EventType != contract.EventReleaseRoom {
		t.Fatalf("outbox=%+v", step.Outbox)
	}
	var release contract.ReleaseRoom
	if err := json.Unmarshal(step.Outbox[0].Payload, &release); err != nil {
		t.Fatalf("unmarshal ReleaseRoom: %v", err)
	}
	if release.BookingID != b.ID.String() || release.ReservationID != resID.String() || release.Reason != "forced_confirmation_failure" {
		t.Fatalf("release=%+v", release)
	}
}

func TestDecideNotificationSentCompletes(t *testing.T) {
	step, ok, err := decideNotificationSent(Saga{State: SagaSendingNotification}, sampleBooking(), contract.NotificationSent{})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if step.NextState != SagaCompleted {
		t.Fatalf("next=%v", step.NextState)
	}
	if len(step.Outbox) != 0 {
		t.Fatalf("expected no outbox, got %+v", step.Outbox)
	}
}

func TestDecideNotificationSentNeverCompensatesForForcedFailureFlag(t *testing.T) {
	step, ok, err := decideNotificationSent(
		Saga{State: SagaSendingNotification, ForceConfirmationFailure: true},
		sampleBooking(),
		contract.NotificationSent{},
	)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if step.NextState != SagaCompleted {
		t.Fatalf("next=%v, want Completed", step.NextState)
	}
	if len(step.Outbox) != 0 {
		t.Fatalf("post-pivot completion emitted compensation: %+v", step.Outbox)
	}
}

func TestDecideGuestValidationFailedCancelsSagaAndBooking(t *testing.T) {
	b := sampleBooking()
	missingID := uuid.NewString()
	step, ok, err := decideGuestValidationFailed(
		Saga{State: SagaValidatingGuests},
		b,
		contract.GuestValidationFailed{BookingID: b.ID.String(), MissingGuestIDs: []string{missingID}},
	)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if step.NextState != SagaCancelled {
		t.Fatalf("next=%v", step.NextState)
	}
	if step.BookingStatus == nil || *step.BookingStatus != StatusCancelled {
		t.Fatalf("booking status=%v", step.BookingStatus)
	}
	if step.FailureReason == nil || !strings.Contains(*step.FailureReason, missingID) {
		t.Fatalf("failure reason=%v", step.FailureReason)
	}
}

func TestDecideRoomReservationFailedCancelsSagaAndBooking(t *testing.T) {
	b := sampleBooking()
	step, ok, err := decideRoomReservationFailed(
		Saga{State: SagaReservingRoom},
		b,
		contract.RoomReservationFailed{BookingID: b.ID.String(), Code: "room_unavailable", Message: "room already reserved"},
	)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if step.NextState != SagaCancelled {
		t.Fatalf("next=%v", step.NextState)
	}
	if step.BookingStatus == nil || *step.BookingStatus != StatusCancelled {
		t.Fatalf("booking status=%v", step.BookingStatus)
	}
	if step.FailureReason == nil || *step.FailureReason != "room_unavailable: room already reserved" {
		t.Fatalf("failure reason=%v", step.FailureReason)
	}
}

func TestDecideRoomReleasedCompletesCompensation(t *testing.T) {
	reservationID := uuid.New()
	reason := forcedConfirmationFailureReason
	step, ok, err := decideRoomReleased(
		Saga{State: SagaCompensating, ReservationID: &reservationID, FailureReason: &reason},
		sampleBooking(),
		contract.RoomReleased{BookingID: uuid.NewString(), ReservationID: reservationID.String()},
	)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if step.NextState != SagaCancelled {
		t.Fatalf("next=%v, want Cancelled", step.NextState)
	}
	if step.BookingStatus == nil || *step.BookingStatus != StatusCancelled {
		t.Fatalf("booking status=%v", step.BookingStatus)
	}
	if len(step.Outbox) != 0 {
		t.Fatalf("completion emitted outbox messages: %+v", step.Outbox)
	}
}

func TestDecideRoomReleasedWrongStateSkips(t *testing.T) {
	reservationID := uuid.New()
	_, ok, err := decideRoomReleased(
		Saga{State: SagaCancelled, ReservationID: &reservationID},
		sampleBooking(),
		contract.RoomReleased{ReservationID: reservationID.String()},
	)
	if err != nil || ok {
		t.Fatalf("expected skip, ok=%v err=%v", ok, err)
	}
}

func TestDecideRoomReleasedRejectsInvalidReservation(t *testing.T) {
	reservationID := uuid.New()
	tests := []struct {
		name  string
		event contract.RoomReleased
	}{
		{name: "malformed", event: contract.RoomReleased{ReservationID: "not-a-uuid"}},
		{name: "mismatch", event: contract.RoomReleased{ReservationID: uuid.NewString()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok, err := decideRoomReleased(
				Saga{State: SagaCompensating, ReservationID: &reservationID},
				sampleBooking(),
				tt.event,
			)
			if err == nil || ok {
				t.Fatalf("expected validation error, ok=%v err=%v", ok, err)
			}
		})
	}
}
