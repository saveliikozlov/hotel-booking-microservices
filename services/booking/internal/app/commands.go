package app

import "github.com/google/uuid"

type CreateBookingArgs struct {
	GuestIDs                 []uuid.UUID
	RoomID                   uuid.UUID
	CheckInDate              string
	CheckOutDate             string
	ForceConfirmationFailure bool
}

type CheckAvailabilityArgs struct {
	RoomID       uuid.UUID
	CheckInDate  string
	CheckOutDate string
}
