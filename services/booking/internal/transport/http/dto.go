package httptransport

import "github.com/google/uuid"

type CreateBookingRequest struct {
	GuestIDs     []uuid.UUID `json:"guestIds"`
	RoomID       uuid.UUID   `json:"roomId"`
	CheckInDate  string      `json:"checkInDate"`
	CheckOutDate string      `json:"checkOutDate"`
}
