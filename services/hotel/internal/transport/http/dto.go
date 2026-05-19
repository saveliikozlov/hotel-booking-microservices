package httptransport

import "github.com/google/uuid"

type CreateHotelRequest struct {
	Name        string `json:"name"`
	Address     string `json:"address"`
	City        string `json:"city"`
	StarRating  int    `json:"starRating"`
	Description string `json:"description"`
}

type UpdateHotelRequest struct {
	Name        string `json:"name"`
	Address     string `json:"address"`
	City        string `json:"city"`
	StarRating  int    `json:"starRating"`
	Description string `json:"description"`
}

type CreateRoomRequest struct {
	HotelID            uuid.UUID `json:"hotelId"`
	RoomNumber         string    `json:"roomNumber"`
	Type               string    `json:"type"`
	PricePerNightCents int       `json:"pricePerNightCents"`
	MaxGuests          int       `json:"maxGuests"`
}

type UpdateRoomRequest struct {
	RoomNumber         string `json:"roomNumber"`
	Type               string `json:"type"`
	PricePerNightCents int    `json:"pricePerNightCents"`
	MaxGuests          int    `json:"maxGuests"`
}
