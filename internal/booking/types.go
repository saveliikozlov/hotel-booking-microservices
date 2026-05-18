package booking

import (
	"time"

	"booking/internal/platform/daterange"
	"github.com/google/uuid"
)

type Booking struct {
	ID              uuid.UUID   `json:"id"`
	RoomID          uuid.UUID   `json:"roomId"`
	CheckInDate     string      `json:"checkInDate"`
	CheckOutDate    string      `json:"checkOutDate"`
	Status          Status      `json:"status"`
	TotalPriceCents int         `json:"totalPriceCents"`
	CreatedAt       time.Time   `json:"createdAt"`
	ExpiresAt       *time.Time  `json:"expiresAt,omitempty"`
	GuestIDs        []uuid.UUID `json:"guestIds"`
}

type storedBooking struct {
	ID              uuid.UUID
	RoomID          uuid.UUID
	CheckInDate     time.Time
	CheckOutDate    time.Time
	Status          Status
	TotalPriceCents int
	CreatedAt       time.Time
	ExpiresAt       *time.Time
	GuestIDs        []uuid.UUID
}

type CreateInput struct {
	GuestIDs     []uuid.UUID `json:"guestIds"`
	RoomID       uuid.UUID   `json:"roomId"`
	CheckInDate  string      `json:"checkInDate"`
	CheckOutDate string      `json:"checkOutDate"`
}

type Availability struct {
	RoomID       uuid.UUID `json:"roomId"`
	CheckInDate  string    `json:"checkInDate"`
	CheckOutDate string    `json:"checkOutDate"`
	Available    bool      `json:"available"`
}

type RoomDetails struct {
	ID                 uuid.UUID `json:"id"`
	HotelID            uuid.UUID `json:"hotelId"`
	RoomNumber         string    `json:"roomNumber"`
	Type               string    `json:"type"`
	PricePerNightCents int       `json:"pricePerNightCents"`
	MaxGuests          int       `json:"maxGuests"`
}

func (b storedBooking) Public() Booking {
	return Booking{
		ID:              b.ID,
		RoomID:          b.RoomID,
		CheckInDate:     daterange.Format(b.CheckInDate),
		CheckOutDate:    daterange.Format(b.CheckOutDate),
		Status:          b.Status,
		TotalPriceCents: b.TotalPriceCents,
		CreatedAt:       b.CreatedAt,
		ExpiresAt:       b.ExpiresAt,
		GuestIDs:        b.GuestIDs,
	}
}

func ValidateDateRange(checkInText, checkOutText string, now time.Time) (time.Time, time.Time, string) {
	return daterange.Validate(checkInText, checkOutText, now)
}

func ValidateCreateInput(in CreateInput, now time.Time) (time.Time, time.Time, string) {
	checkIn, checkOut, msg := ValidateDateRange(in.CheckInDate, in.CheckOutDate, now)
	if msg != "" {
		return time.Time{}, time.Time{}, msg
	}
	if in.RoomID == uuid.Nil {
		return time.Time{}, time.Time{}, "roomId is required"
	}
	if len(in.GuestIDs) == 0 {
		return time.Time{}, time.Time{}, "at least one guest is required"
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range in.GuestIDs {
		if id == uuid.Nil {
			return time.Time{}, time.Time{}, "guestIds must contain UUID values"
		}
		if seen[id] {
			return time.Time{}, time.Time{}, "guestIds must be unique"
		}
		seen[id] = true
	}
	return checkIn, checkOut, ""
}
