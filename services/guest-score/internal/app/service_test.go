package app

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeGuestClient struct {
	profile GuestProfile
	err     error
}

func (f fakeGuestClient) GetGuest(context.Context, uuid.UUID) (GuestProfile, error) {
	return f.profile, f.err
}

type fakeAnalyticsClient struct {
	summary GuestBookingSummary
	err     error
}

func (f fakeAnalyticsClient) GuestBookingSummary(context.Context, uuid.UUID) (GuestBookingSummary, error) {
	return f.summary, f.err
}

func TestEvaluateApprovesStrongGuest(t *testing.T) {
	guestID := uuid.New()
	svc := NewService(
		fakeGuestClient{profile: GuestProfile{ID: guestID, Email: "alice@example.com", Phone: "+380"}},
		fakeAnalyticsClient{summary: GuestBookingSummary{GuestID: guestID, CompletedBookings: 3}},
	)

	got, err := svc.Evaluate(context.Background(), guestID)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Decision != DecisionApproved || got.Score != 95 {
		t.Fatalf("evaluation = %+v, want approved score 95", got)
	}
}

func TestEvaluateRequiresPrepaymentForWeakGuest(t *testing.T) {
	guestID := uuid.New()
	svc := NewService(
		fakeGuestClient{profile: GuestProfile{ID: guestID, Email: "alice@example.com"}},
		fakeAnalyticsClient{summary: GuestBookingSummary{GuestID: guestID, CancelledBookings: 1}},
	)

	got, err := svc.Evaluate(context.Background(), guestID)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got.Decision != DecisionPrepaymentRequired || got.Score != 40 {
		t.Fatalf("evaluation = %+v, want prepayment score 40", got)
	}
}

func TestEvaluateFailsClosedWhenSignalUnavailable(t *testing.T) {
	guestID := uuid.New()
	svc := NewService(
		fakeGuestClient{err: errors.New("guest down")},
		fakeAnalyticsClient{summary: GuestBookingSummary{GuestID: guestID}},
	)

	got, err := svc.Evaluate(context.Background(), guestID)
	if !errors.Is(err, ErrSignalUnavailable) {
		t.Fatalf("error = %v, want ErrSignalUnavailable", err)
	}
	if got.Decision != DecisionPrepaymentRequired || got.Score != 40 {
		t.Fatalf("evaluation = %+v, want fail-closed prepayment", got)
	}
}
