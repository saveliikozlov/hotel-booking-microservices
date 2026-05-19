package app

import "github.com/google/uuid"

type CreateBookingArgs struct {
	GuestIDs     []uuid.UUID
	RoomID       uuid.UUID
	CheckInDate  string
	CheckOutDate string
}

type CheckAvailabilityArgs struct {
	RoomID       uuid.UUID
	CheckInDate  string
	CheckOutDate string
}
