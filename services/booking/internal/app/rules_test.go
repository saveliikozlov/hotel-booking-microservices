package app

import (
	"reflect"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"
)

func TestNightsAndTotalPrice(t *testing.T) {
	checkIn, _ := daterange.Parse("2026-06-01")
	checkOut, _ := daterange.Parse("2026-06-04")

	nights := daterange.Nights(checkIn, checkOut)
	total := TotalPriceCents(12500, nights)

	if nights != 3 {
		t.Fatalf("nights = %d, want 3", nights)
	}
	if total != 37500 {
		t.Fatalf("total = %d, want 37500", total)
	}
}

func TestOverlapsUsesCheckoutExclusiveRanges(t *testing.T) {
	existingIn, _ := daterange.Parse("2026-06-01")
	existingOut, _ := daterange.Parse("2026-06-03")
	requestIn, _ := daterange.Parse("2026-06-03")
	requestOut, _ := daterange.Parse("2026-06-05")

	if Overlaps(existingIn, existingOut, requestIn, requestOut) {
		t.Fatal("adjacent checkout/checkin ranges should not overlap")
	}
}

func TestActiveStatusesBlockAvailability(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		want   bool
	}{
		{name: "confirmed", status: StatusConfirmed, want: true},
		{name: "pending", status: StatusPending, want: true},
		{name: "cancelling", status: StatusCancelling, want: true},
		{name: "cancelled", status: StatusCancelled, want: false},
		{name: "expired", status: StatusExpired, want: false},
		{name: "completed", status: StatusCompleted, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BlocksAvailability(tt.status); got != tt.want {
				t.Fatalf("BlocksAvailability() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBookingModelHasNoLegacyExpiryField(t *testing.T) {
	if _, found := reflect.TypeOf(Booking{}).FieldByName("ExpiresAt"); found {
		t.Fatal("Booking still exposes legacy ExpiresAt field")
	}
	if _, found := reflect.TypeOf(StoredBooking{}).FieldByName("ExpiresAt"); found {
		t.Fatal("StoredBooking still contains legacy ExpiresAt field")
	}
}
