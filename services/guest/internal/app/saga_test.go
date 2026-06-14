package app

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
)

type fakeGuestValidator struct {
	bookingID uuid.UUID
	guestIDs  []uuid.UUID
}

func (f *fakeGuestValidator) ValidateGuests(_ context.Context, bookingID uuid.UUID, guestIDs []uuid.UUID) error {
	f.bookingID = bookingID
	f.guestIDs = guestIDs
	return nil
}

func TestSagaHandlerValidatesCommandAndDelegates(t *testing.T) {
	store := &fakeGuestValidator{}
	handler := NewSagaHandler(store)
	bookingID := uuid.New()
	guestIDs := []uuid.UUID{uuid.New(), uuid.New()}

	err := handler.OnValidateGuests(context.Background(), contract.ValidateGuests{
		BookingID: bookingID.String(),
		GuestIDs:  []string{guestIDs[0].String(), guestIDs[1].String()},
	})
	if err != nil {
		t.Fatalf("OnValidateGuests: %v", err)
	}
	if store.bookingID != bookingID {
		t.Fatalf("booking ID = %s, want %s", store.bookingID, bookingID)
	}
	if len(store.guestIDs) != 2 || store.guestIDs[0] != guestIDs[0] || store.guestIDs[1] != guestIDs[1] {
		t.Fatalf("guest IDs = %v, want %v", store.guestIDs, guestIDs)
	}
}

func TestSagaHandlerRejectsMalformedGuestID(t *testing.T) {
	handler := NewSagaHandler(&fakeGuestValidator{})
	err := handler.OnValidateGuests(context.Background(), contract.ValidateGuests{
		BookingID: uuid.NewString(),
		GuestIDs:  []string{"not-a-uuid"},
	})
	if err == nil {
		t.Fatal("expected malformed guest ID error")
	}
}
