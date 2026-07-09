package httptransport

import "github.com/google/uuid"

type EvaluateRequest struct {
	GuestID    uuid.UUID `json:"guestId"`
	RoomID     uuid.UUID `json:"roomId"`
	GuestCount int       `json:"guestCount"`
	Nights     int       `json:"nights"`
}
