package rabbitmq

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
)

type fakeSagaHandler struct {
	reserveMessageID uuid.UUID
	reserve          contract.ReserveRoom
	releaseMessageID uuid.UUID
	release          contract.ReleaseRoom
}

func (f *fakeSagaHandler) OnReserveRoom(_ context.Context, messageID uuid.UUID, event contract.ReserveRoom) error {
	f.reserveMessageID = messageID
	f.reserve = event
	return nil
}

func (f *fakeSagaHandler) OnReleaseRoom(_ context.Context, messageID uuid.UUID, event contract.ReleaseRoom) error {
	f.releaseMessageID = messageID
	f.release = event
	return nil
}

func TestDispatchReserveRoom(t *testing.T) {
	handler := &fakeSagaHandler{}
	messageID := uuid.New()
	err := dispatch(context.Background(), handler, messageID, contract.EventReserveRoom, []byte(`{"bookingId":"b","roomId":"r","checkInDate":"2099-06-01","checkOutDate":"2099-06-03","guestCount":2}`))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if handler.reserveMessageID != messageID || handler.reserve.BookingID != "b" || handler.reserve.GuestCount != 2 {
		t.Fatalf("event = %+v id=%s", handler.reserve, handler.reserveMessageID)
	}
}

func TestDispatchReleaseRoom(t *testing.T) {
	handler := &fakeSagaHandler{}
	messageID := uuid.New()
	err := dispatch(context.Background(), handler, messageID, contract.EventReleaseRoom, []byte(`{"bookingId":"b","reservationId":"res","reason":"forced_confirmation_failure"}`))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if handler.releaseMessageID != messageID || handler.release.BookingID != "b" || handler.release.ReservationID != "res" {
		t.Fatalf("event = %+v id=%s", handler.release, handler.releaseMessageID)
	}
}

func TestDispatchRejectsUnsupportedEvent(t *testing.T) {
	handler := &fakeSagaHandler{}
	if err := dispatch(context.Background(), handler, uuid.New(), "saga.unknown", []byte(`{}`)); err == nil {
		t.Fatal("unsupported event should error")
	}
}
