package booking

import (
	"testing"
	"time"

	"booking/internal/platform/daterange"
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
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		status    Status
		expiresAt *time.Time
		want      bool
	}{
		{name: "confirmed", status: StatusConfirmed, want: true},
		{name: "pending before expiry", status: StatusPending, expiresAt: ptrTime(now.Add(time.Minute)), want: true},
		{name: "pending after expiry", status: StatusPending, expiresAt: ptrTime(now.Add(-time.Minute)), want: false},
		{name: "cancelled", status: StatusCancelled, want: false},
		{name: "expired", status: StatusExpired, want: false},
		{name: "completed", status: StatusCompleted, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BlocksAvailability(tt.status, tt.expiresAt, now); got != tt.want {
				t.Fatalf("BlocksAvailability() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestConfirmRequiresNonExpiredPending(t *testing.T) {
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	if err := CanConfirm(StatusPending, ptrTime(now.Add(time.Minute)), now); err != nil {
		t.Fatalf("CanConfirm(non-expired pending) error = %v", err)
	}
	if err := CanConfirm(StatusPending, ptrTime(now.Add(-time.Minute)), now); err == nil {
		t.Fatal("CanConfirm(expired pending) succeeded")
	}
	if err := CanConfirm(StatusConfirmed, nil, now); err == nil {
		t.Fatal("CanConfirm(confirmed) succeeded")
	}
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
