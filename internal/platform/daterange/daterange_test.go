package daterange

import (
	"testing"
	"time"
)

func TestValidateRejectsPastCheckIn(t *testing.T) {
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	_, _, msg := Validate("2026-05-17", "2026-05-19", now)

	if msg != "checkInDate must not be in the past" {
		t.Fatalf("message = %q, want %q", msg, "checkInDate must not be in the past")
	}
}

func TestFutureRangeNightsAndFormat(t *testing.T) {
	now := time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

	checkIn, checkOut, msg := Validate(" 2026-06-01 ", "2026-06-04", now)

	if msg != "" {
		t.Fatalf("message = %q, want empty", msg)
	}
	if got := Nights(checkIn, checkOut); got != 3 {
		t.Fatalf("Nights() = %d, want 3", got)
	}
	if got := Format(checkIn); got != "2026-06-01" {
		t.Fatalf("Format(checkIn) = %q, want %q", got, "2026-06-01")
	}
}
