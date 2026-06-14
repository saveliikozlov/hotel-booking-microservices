package rabbitmq

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
)

type sagaHandlerFunc func(context.Context, contract.ValidateGuests) error

func (f sagaHandlerFunc) OnValidateGuests(ctx context.Context, event contract.ValidateGuests) error {
	return f(ctx, event)
}

func TestDispatchValidateGuests(t *testing.T) {
	var got contract.ValidateGuests
	handler := sagaHandlerFunc(func(_ context.Context, event contract.ValidateGuests) error {
		got = event
		return nil
	})

	err := dispatch(context.Background(), handler, contract.EventValidateGuests, []byte(`{"bookingId":"b","guestIds":["g"]}`))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if got.BookingID != "b" || len(got.GuestIDs) != 1 || got.GuestIDs[0] != "g" {
		t.Fatalf("event = %+v", got)
	}
}

func TestDispatchRejectsUnsupportedEvent(t *testing.T) {
	handler := sagaHandlerFunc(func(context.Context, contract.ValidateGuests) error { return nil })
	if err := dispatch(context.Background(), handler, "saga.unknown", []byte(`{}`)); err == nil {
		t.Fatal("unsupported event should error")
	}
}
