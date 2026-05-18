package hotel

import (
	"strings"

	"github.com/google/uuid"
)

type Hotel struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Address     string    `json:"address"`
	City        string    `json:"city"`
	StarRating  int       `json:"starRating"`
	Description string    `json:"description"`
	Rooms       []Room    `json:"rooms,omitempty"`
}

type Room struct {
	ID                 uuid.UUID `json:"id"`
	HotelID            uuid.UUID `json:"hotelId"`
	RoomNumber         string    `json:"roomNumber"`
	Type               string    `json:"type"`
	PricePerNightCents int       `json:"pricePerNightCents"`
	MaxGuests          int       `json:"maxGuests"`
}

type Availability struct {
	RoomID       uuid.UUID `json:"roomId"`
	CheckInDate  string    `json:"checkInDate"`
	CheckOutDate string    `json:"checkOutDate"`
	Available    bool      `json:"available"`
}

type HotelInput struct {
	Name        string `json:"name"`
	Address     string `json:"address"`
	City        string `json:"city"`
	StarRating  int    `json:"starRating"`
	Description string `json:"description"`
}

type RoomInput struct {
	HotelID            uuid.UUID `json:"hotelId"`
	RoomNumber         string    `json:"roomNumber"`
	Type               string    `json:"type"`
	PricePerNightCents int       `json:"pricePerNightCents"`
	MaxGuests          int       `json:"maxGuests"`
}

var validRoomTypes = map[string]bool{
	"Single": true,
	"Double": true,
	"Suite":  true,
	"Deluxe": true,
}

func trimHotelInput(in *HotelInput) {
	in.Name = strings.TrimSpace(in.Name)
	in.Address = strings.TrimSpace(in.Address)
	in.City = strings.TrimSpace(in.City)
	in.Description = strings.TrimSpace(in.Description)
}

func trimRoomInput(in *RoomInput) {
	in.RoomNumber = strings.TrimSpace(in.RoomNumber)
	in.Type = strings.TrimSpace(in.Type)
}

func ValidateHotelInput(in *HotelInput) string {
	trimHotelInput(in)
	switch {
	case in.Name == "":
		return "name is required"
	case in.Address == "":
		return "address is required"
	case in.City == "":
		return "city is required"
	case in.StarRating < 1 || in.StarRating > 5:
		return "starRating must be between 1 and 5"
	case in.Description == "":
		return "description is required"
	default:
		return ""
	}
}

func ValidateRoomInput(in *RoomInput, requireHotel bool) string {
	trimRoomInput(in)
	switch {
	case requireHotel && in.HotelID == uuid.Nil:
		return "hotelId is required"
	case in.RoomNumber == "":
		return "roomNumber is required"
	case !validRoomTypes[in.Type]:
		return "type must be one of Single, Double, Suite, Deluxe"
	case in.PricePerNightCents <= 0:
		return "pricePerNightCents must be positive"
	case in.MaxGuests <= 0:
		return "maxGuests must be positive"
	default:
		return ""
	}
}
