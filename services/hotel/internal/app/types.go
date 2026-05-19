package app

import (
	"errors"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrReferenced = errors.New("record is referenced")
	ErrDuplicate  = errors.New("duplicate record")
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

var validRoomTypes = map[string]bool{
	"Single": true,
	"Double": true,
	"Suite":  true,
	"Deluxe": true,
}

func NewHotel(id uuid.UUID, name, address, city string, starRating int, description string) (Hotel, error) {
	name = strings.TrimSpace(name)
	address = strings.TrimSpace(address)
	city = strings.TrimSpace(city)
	description = strings.TrimSpace(description)
	switch {
	case name == "":
		return Hotel{}, ValidationError{Message: "name is required"}
	case address == "":
		return Hotel{}, ValidationError{Message: "address is required"}
	case city == "":
		return Hotel{}, ValidationError{Message: "city is required"}
	case starRating < 1 || starRating > 5:
		return Hotel{}, ValidationError{Message: "starRating must be between 1 and 5"}
	case description == "":
		return Hotel{}, ValidationError{Message: "description is required"}
	default:
		if id == uuid.Nil {
			id = uuid.New()
		}
		return Hotel{
			ID:          id,
			Name:        name,
			Address:     address,
			City:        city,
			StarRating:  starRating,
			Description: description,
		}, nil
	}
}

func NewRoom(id uuid.UUID, hotelID uuid.UUID, roomNumber, roomType string, pricePerNightCents int, maxGuests int) (Room, error) {
	roomNumber = strings.TrimSpace(roomNumber)
	roomType = strings.TrimSpace(roomType)
	switch {
	case hotelID == uuid.Nil:
		return Room{}, ValidationError{Message: "hotelId is required"}
	case roomNumber == "":
		return Room{}, ValidationError{Message: "roomNumber is required"}
	case !validRoomTypes[roomType]:
		return Room{}, ValidationError{Message: "type must be one of Single, Double, Suite, Deluxe"}
	case pricePerNightCents <= 0:
		return Room{}, ValidationError{Message: "pricePerNightCents must be positive"}
	case maxGuests <= 0:
		return Room{}, ValidationError{Message: "maxGuests must be positive"}
	default:
		if id == uuid.Nil {
			id = uuid.New()
		}
		return Room{
			ID:                 id,
			HotelID:            hotelID,
			RoomNumber:         roomNumber,
			Type:               roomType,
			PricePerNightCents: pricePerNightCents,
			MaxGuests:          maxGuests,
		}, nil
	}
}
