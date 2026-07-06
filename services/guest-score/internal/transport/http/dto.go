package httptransport

import "github.com/google/uuid"

type EvaluateRequest struct {
	GuestID uuid.UUID `json:"guestId"`
}
