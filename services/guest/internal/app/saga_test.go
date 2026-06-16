package app

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
)

type fakeGuestValidator struct {
	command ValidateGuestsCommand
}

func (f *fakeGuestValidator) ValidateGuests(_ context.Context, command ValidateGuestsCommand) error {
	f.command = command
	return nil
}

func TestSagaHandlerValidatesCommandAndDelegates(t *testing.T) {
	store := &fakeGuestValidator{}
	handler := NewSagaHandler(store)
	messageID := uuid.New()
	bookingID := uuid.New()
	guestIDs := []uuid.UUID{uuid.New(), uuid.New()}

	err := handler.OnValidateGuests(context.Background(), messageID, contract.ValidateGuests{
		BookingID: bookingID.String(),
		GuestIDs:  []string{guestIDs[0].String(), guestIDs[1].String()},
	})
	if err != nil {
		t.Fatalf("OnValidateGuests: %v", err)
	}
	if store.command.MessageID != messageID {
		t.Fatalf("message ID = %s, want %s", store.command.MessageID, messageID)
	}
	if store.command.BookingID != bookingID {
		t.Fatalf("booking ID = %s, want %s", store.command.BookingID, bookingID)
	}
	if len(store.command.GuestIDs) != 2 || store.command.GuestIDs[0] != guestIDs[0] || store.command.GuestIDs[1] != guestIDs[1] {
		t.Fatalf("guest IDs = %v, want %v", store.command.GuestIDs, guestIDs)
	}
}

func TestSagaHandlerRejectsMalformedGuestID(t *testing.T) {
	handler := NewSagaHandler(&fakeGuestValidator{})
	err := handler.OnValidateGuests(context.Background(), uuid.New(), contract.ValidateGuests{
		BookingID: uuid.NewString(),
		GuestIDs:  []string{"not-a-uuid"},
	})
	if err == nil {
		t.Fatal("expected malformed guest ID error")
	}
}
