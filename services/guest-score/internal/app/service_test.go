package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

var fixedNow = time.Date(2026, 7, 9, 12, 0, 0, 0, time.UTC)

type fakeGuestClient struct {
	profile GuestProfile
	err     error
}

func (f fakeGuestClient) GetGuest(context.Context, uuid.UUID) (GuestProfile, error) {
	return f.profile, f.err
}

type fakeRoomClient struct {
	room RoomProfile
	err  error
}

func (f fakeRoomClient) GetRoom(context.Context, uuid.UUID) (RoomProfile, error) {
	return f.room, f.err
}

func TestEvaluateApprovesEstablishedGuestForPremiumBooking(t *testing.T) {
	guestID := uuid.New()
	roomID := uuid.New()
	svc := NewService(
		fakeGuestClient{profile: GuestProfile{ID: guestID, CreatedAt: fixedNow.AddDate(0, 0, -120)}},
		fakeRoomClient{room: RoomProfile{ID: roomID, Type: "Suite", PricePerNightCents: 35000, MaxGuests: 2}},
		func() time.Time { return fixedNow },
	)

	got, err := svc.Evaluate(context.Background(), EvaluationRequest{
		GuestID:    guestID,
		RoomID:     roomID,
		GuestCount: 1,
		Nights:     3,
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Decision != DecisionApproved || got.Score != 60 {
		t.Fatalf("evaluation = %+v, want approved score 60", got)
	}
	wantReasons := []string{"known_guest", "established_guest", "premium_room", "high_nightly_rate", "high_booking_value"}
	if !sameStrings(got.Reasons, wantReasons) {
		t.Fatalf("reasons = %v, want %v", got.Reasons, wantReasons)
	}
}

func TestEvaluateRequiresPrepaymentForNewGuestPremiumBooking(t *testing.T) {
	guestID := uuid.New()
	roomID := uuid.New()
	svc := NewService(
		fakeGuestClient{profile: GuestProfile{ID: guestID, CreatedAt: fixedNow.Add(-2 * time.Hour)}},
		fakeRoomClient{room: RoomProfile{ID: roomID, Type: "Suite", PricePerNightCents: 35000, MaxGuests: 2}},
		func() time.Time { return fixedNow },
	)

	got, err := svc.Evaluate(context.Background(), EvaluationRequest{
		GuestID:    guestID,
		RoomID:     roomID,
		GuestCount: 1,
		Nights:     3,
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Decision != DecisionPrepaymentRequired || got.Score != 45 {
		t.Fatalf("evaluation = %+v, want prepayment score 45", got)
	}
}

func TestEvaluateDeclinesVeryHighRiskBooking(t *testing.T) {
	guestID := uuid.New()
	roomID := uuid.New()
	svc := NewService(
		fakeGuestClient{profile: GuestProfile{ID: guestID, CreatedAt: fixedNow.Add(-2 * time.Hour)}},
		fakeRoomClient{room: RoomProfile{ID: roomID, Type: "Deluxe", PricePerNightCents: 35000, MaxGuests: 2}},
		func() time.Time { return fixedNow },
	)

	got, err := svc.Evaluate(context.Background(), EvaluationRequest{
		GuestID:    guestID,
		RoomID:     roomID,
		GuestCount: 2,
		Nights:     8,
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Decision != DecisionDeclined || got.Score != 35 {
		t.Fatalf("evaluation = %+v, want declined score 35", got)
	}
}

func TestEvaluateDeclinesWhenGuestIsMissing(t *testing.T) {
	guestID := uuid.New()
	roomID := uuid.New()
	svc := NewService(
		fakeGuestClient{err: ErrGuestNotFound},
		fakeRoomClient{room: RoomProfile{ID: roomID, Type: "Double", PricePerNightCents: 10000, MaxGuests: 2}},
		func() time.Time { return fixedNow },
	)

	got, err := svc.Evaluate(context.Background(), EvaluationRequest{
		GuestID:    guestID,
		RoomID:     roomID,
		GuestCount: 1,
		Nights:     2,
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Decision != DecisionDeclined || got.Score != 0 || !sameStrings(got.Reasons, []string{"guest_not_found"}) {
		t.Fatalf("evaluation = %+v, want guest_not_found decline", got)
	}
}

func TestEvaluateDeclinesWhenRoomIsMissing(t *testing.T) {
	guestID := uuid.New()
	roomID := uuid.New()
	svc := NewService(
		fakeGuestClient{profile: GuestProfile{ID: guestID, CreatedAt: fixedNow.AddDate(0, 0, -30)}},
		fakeRoomClient{err: ErrRoomNotFound},
		func() time.Time { return fixedNow },
	)

	got, err := svc.Evaluate(context.Background(), EvaluationRequest{
		GuestID:    guestID,
		RoomID:     roomID,
		GuestCount: 1,
		Nights:     2,
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Decision != DecisionDeclined || got.Score != 0 || !sameStrings(got.Reasons, []string{"room_not_found"}) {
		t.Fatalf("evaluation = %+v, want room_not_found decline", got)
	}
}

func TestEvaluateReturnsDegradedResultWhenSignalFails(t *testing.T) {
	guestID := uuid.New()
	roomID := uuid.New()
	svc := NewService(
		fakeGuestClient{err: errors.New("guest down")},
		fakeRoomClient{room: RoomProfile{ID: roomID}},
		func() time.Time { return fixedNow },
	)

	got, err := svc.Evaluate(context.Background(), EvaluationRequest{
		GuestID:    guestID,
		RoomID:     roomID,
		GuestCount: 1,
		Nights:     1,
	})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !got.Degraded || !sameStrings(got.Reasons, []string{"known_guest", "guest_signal_unavailable"}) {
		t.Fatalf("evaluation = %+v, want degraded guest signal", got)
	}
}

func sameStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
