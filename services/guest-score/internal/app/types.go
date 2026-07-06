package app

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

const (
	DecisionApproved           = "approved"
	DecisionPrepaymentRequired = "prepayment_required"
	DecisionDeclined           = "declined"
)

var ErrSignalUnavailable = errors.New("guest score signal unavailable")

type GuestProfile struct {
	ID    uuid.UUID
	Email string
	Phone string
}

type GuestBookingSummary struct {
	GuestID           uuid.UUID
	CompletedBookings int64
	CancelledBookings int64
	RecentBookings    int64
}

type Evaluation struct {
	GuestID  uuid.UUID `json:"guestId"`
	Score    int       `json:"score"`
	Decision string    `json:"decision"`
	Reasons  []string  `json:"reasons"`
}

type GuestClient interface {
	GetGuest(ctx context.Context, guestID uuid.UUID) (GuestProfile, error)
}

type AnalyticsClient interface {
	GuestBookingSummary(ctx context.Context, guestID uuid.UUID) (GuestBookingSummary, error)
}

func score(profile GuestProfile, summary GuestBookingSummary) Evaluation {
	value := 50
	reasons := []string{"known_guest"}
	if strings.TrimSpace(profile.Phone) != "" {
		value += 10
		reasons = append(reasons, "phone_present")
	}
	if strings.TrimSpace(profile.Email) != "" {
		value += 5
		reasons = append(reasons, "email_present")
	}
	completedBonus := int(summary.CompletedBookings) * 10
	if completedBonus > 30 {
		completedBonus = 30
	}
	if completedBonus > 0 {
		value += completedBonus
		reasons = append(reasons, "completed_bookings")
	}
	cancelledPenalty := int(summary.CancelledBookings) * 15
	if cancelledPenalty > 30 {
		cancelledPenalty = 30
	}
	if cancelledPenalty > 0 {
		value -= cancelledPenalty
		reasons = append(reasons, "cancelled_bookings")
	}
	if summary.RecentBookings > 0 {
		reasons = append(reasons, "recent_booking_activity")
	}
	if value < 0 {
		value = 0
	}
	if value > 100 {
		value = 100
	}
	decision := DecisionDeclined
	switch {
	case value >= 60:
		decision = DecisionApproved
	case value >= 40:
		decision = DecisionPrepaymentRequired
	}
	return Evaluation{
		GuestID:  profile.ID,
		Score:    value,
		Decision: decision,
		Reasons:  reasons,
	}
}
