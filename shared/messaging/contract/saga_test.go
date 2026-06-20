package contract

import "testing"

func TestSagaRoutingKeysAreDistinct(t *testing.T) {
	keys := []string{
		EventValidateGuests, EventGuestsValidated, EventGuestValidationFailed,
		EventReserveRoom, EventRoomReserved, EventRoomReservationFailed,
		EventReleaseRoom, EventRoomReleased, EventBookingConfirmed,
		EventNotificationSent, EventNotificationFailed,
	}
	seen := map[string]bool{}
	for _, k := range keys {
		if k == "" {
			t.Fatal("empty routing key")
		}
		if seen[k] {
			t.Fatalf("duplicate routing key %q", k)
		}
		seen[k] = true
	}
	if SagaExchange == "" || BookingRepliesQueue == "" {
		t.Fatal("missing saga topology names")
	}
}
