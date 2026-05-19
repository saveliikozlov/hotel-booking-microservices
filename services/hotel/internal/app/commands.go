package app

import "github.com/google/uuid"

type CreateHotelArgs struct {
	Name        string
	Address     string
	City        string
	StarRating  int
	Description string
}

type UpdateHotelArgs struct {
	Name        string
	Address     string
	City        string
	StarRating  int
	Description string
}

type CreateRoomArgs struct {
	HotelID            uuid.UUID
	RoomNumber         string
	Type               string
	PricePerNightCents int
	MaxGuests          int
}

type UpdateRoomArgs struct {
	RoomNumber         string
	Type               string
	PricePerNightCents int
	MaxGuests          int
}
