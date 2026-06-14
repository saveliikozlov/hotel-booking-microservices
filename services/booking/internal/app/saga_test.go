package app

import (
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
