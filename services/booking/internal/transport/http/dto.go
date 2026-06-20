package httptransport

import (
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/google/uuid"
)

type CreateBookingRequest struct {
	GuestIDs                 []uuid.UUID `json:"guestIds"`
	RoomID                   uuid.UUID   `json:"roomId"`
	CheckInDate              string      `json:"checkInDate"`
	CheckOutDate             string      `json:"checkOutDate"`
	ForceConfirmationFailure bool        `json:"forceConfirmationFailure,omitempty"`
}

type CreateBookingResponse struct {
	app.Booking
	CorrelationID string `json:"correlationId"`
}

type BookingView struct {
	app.Booking
	Saga *app.SagaView `json:"saga,omitempty"`
}
