package rabbitmq

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
)

type sagaHandlerFunc func(context.Context, uuid.UUID, contract.ValidateGuests) error

func (f sagaHandlerFunc) OnValidateGuests(ctx context.Context, messageID uuid.UUID, event contract.ValidateGuests) error {
	return f(ctx, messageID, event)
}

func TestDispatchValidateGuests(t *testing.T) {
	messageID := uuid.New()
	var got contract.ValidateGuests
	var gotMessageID uuid.UUID
	handler := sagaHandlerFunc(func(_ context.Context, id uuid.UUID, event contract.ValidateGuests) error {
		gotMessageID = id
		got = event
		return nil
	})

	err := dispatch(context.Background(), handler, messageID, contract.EventValidateGuests, []byte(`{"bookingId":"b","guestIds":["g"]}`))
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if gotMessageID != messageID {
		t.Fatalf("message id = %s, want %s", gotMessageID, messageID)
	}
	if got.BookingID != "b" || len(got.GuestIDs) != 1 || got.GuestIDs[0] != "g" {
		t.Fatalf("event = %+v", got)
	}
}

func TestDispatchRejectsUnsupportedEvent(t *testing.T) {
	handler := sagaHandlerFunc(func(context.Context, uuid.UUID, contract.ValidateGuests) error { return nil })
	if err := dispatch(context.Background(), handler, uuid.New(), "saga.unknown", []byte(`{}`)); err == nil {
		t.Fatal("unsupported event should error")
	}
}
