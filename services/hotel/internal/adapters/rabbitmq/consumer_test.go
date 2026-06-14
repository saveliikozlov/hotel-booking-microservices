package rabbitmq

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
)

type sagaHandlerFunc func(context.Context, contract.ReserveRoom) error

func (f sagaHandlerFunc) OnReserveRoom(ctx context.Context, event contract.ReserveRoom) error {
	return f(ctx, event)
}

func TestDispatchReserveRoom(t *testing.T) {
	var got contract.ReserveRoom
	handler := sagaHandlerFunc(func(_ context.Context, event contract.ReserveRoom) error { got = event; return nil })
	err := dispatch(context.Background(), handler, contract.EventReserveRoom, []byte(`{"bookingId":"b","roomId":"r","checkInDate":"2099-06-01","checkOutDate":"2099-06-03","guestCount":2}`))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if got.BookingID != "b" || got.RoomID != "r" || got.GuestCount != 2 {
		t.Fatalf("event = %+v", got)
	}
}

func TestDispatchRejectsUnsupportedEvent(t *testing.T) {
	handler := sagaHandlerFunc(func(context.Context, contract.ReserveRoom) error { return nil })
	if err := dispatch(context.Background(), handler, "saga.unknown", []byte(`{}`)); err == nil {
		t.Fatal("unsupported event should error")
	}
}
