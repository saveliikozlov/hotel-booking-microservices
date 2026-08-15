package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	DecisionApproved           = "approved"
	DecisionPrepaymentRequired = "prepayment_required"
	DecisionDeclined           = "declined"
)

var (
	ErrSignalUnavailable = errors.New("guest score signal unavailable")
	ErrGuestNotFound     = errors.New("guest not found")
	ErrRoomNotFound      = errors.New("room not found")
)

type GuestProfile struct {
	ID        uuid.UUID
	Email     string
	Phone     string
	CreatedAt time.Time
}

type RoomProfile struct {
	ID                 uuid.UUID
	Type               string
	PricePerNightCents int
	MaxGuests          int
}

type EvaluationRequest struct {
	GuestID    uuid.UUID
	RoomID     uuid.UUID
	GuestCount int
	Nights     int
}

type Evaluation struct {
	GuestID  uuid.UUID `json:"guestId"`
	RoomID   uuid.UUID `json:"roomId,omitempty"`
	Score    int       `json:"score"`
	Decision string    `json:"decision"`
	Reasons  []string  `json:"reasons"`
	Degraded bool      `json:"degraded"`
}

type GuestClient interface {
	GetGuest(ctx context.Context, guestID uuid.UUID) (GuestProfile, error)
}

type RoomClient interface {
	GetRoom(ctx context.Context, roomID uuid.UUID) (RoomProfile, error)
}

func score(now time.Time, profile GuestProfile, room RoomProfile, req EvaluationRequest) Evaluation {
	value := 75
	reasons := []string{"known_guest"}
	if profile.CreatedAt.IsZero() {
		// Older deployments may not populate createdAt; keep the signal neutral.
	} else if now.Sub(profile.CreatedAt) < 24*time.Hour {
		value -= 10
		reasons = append(reasons, "new_guest_account")
	} else if now.Sub(profile.CreatedAt) < 7*24*time.Hour {
		value -= 5
		reasons = append(reasons, "recent_guest_account")
	} else if now.Sub(profile.CreatedAt) >= 90*24*time.Hour {
		value += 5
		reasons = append(reasons, "established_guest")
	}
	roomType := strings.TrimSpace(room.Type)
	if roomType == "Suite" || roomType == "Deluxe" {
		value -= 5
		reasons = append(reasons, "premium_room")
	}
	if room.PricePerNightCents >= 25000 {
		value -= 5
		reasons = append(reasons, "high_nightly_rate")
	}
	totalPriceCents := room.PricePerNightCents * req.Nights
	if totalPriceCents >= 100000 {
		value -= 10
		reasons = append(reasons, "high_booking_value")
	}
	if req.Nights >= 7 {
		value -= 5
		reasons = append(reasons, "long_stay")
	}
	if room.MaxGuests > 0 && req.GuestCount == room.MaxGuests {
		value -= 5
		reasons = append(reasons, "room_at_capacity")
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
		RoomID:   room.ID,
		Score:    value,
		Decision: decision,
		Reasons:  reasons,
	}
}
