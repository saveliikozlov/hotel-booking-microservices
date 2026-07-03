package app

import (
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"

	"github.com/google/uuid"
)

type Booking struct {
	ID              uuid.UUID   `json:"id"`
	OwnerSubject    string      `json:"-"`
	RoomID          uuid.UUID   `json:"roomId"`
	CheckInDate     string      `json:"checkInDate"`
	CheckOutDate    string      `json:"checkOutDate"`
	Status          Status      `json:"status"`
	TotalPriceCents int         `json:"totalPriceCents"`
	CreatedAt       time.Time   `json:"createdAt"`
	GuestIDs        []uuid.UUID `json:"guestIds"`
}

type StoredBooking struct {
	ID              uuid.UUID
	OwnerSubject    string
	RoomID          uuid.UUID
	CheckInDate     time.Time
	CheckOutDate    time.Time
	Status          Status
	TotalPriceCents int
	CreatedAt       time.Time
	GuestIDs        []uuid.UUID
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

type RoomReplica struct {
	ID                 uuid.UUID
	HotelID            uuid.UUID
	RoomNumber         string
	Type               string
	PricePerNightCents int
	MaxGuests          int
	ReplicaLSN         int64
	IsDeleted          bool
}

type GuestReplica struct {
	ID         uuid.UUID
	FirstName  string
	LastName   string
	Email      string
	Phone      string
	CreatedAt  time.Time
	ReplicaLSN int64
	IsDeleted  bool
}

func (b StoredBooking) Public() Booking {
	return Booking{
		ID:              b.ID,
		OwnerSubject:    b.OwnerSubject,
		RoomID:          b.RoomID,
		CheckInDate:     daterange.Format(b.CheckInDate),
		CheckOutDate:    daterange.Format(b.CheckOutDate),
		Status:          b.Status,
		TotalPriceCents: b.TotalPriceCents,
		CreatedAt:       b.CreatedAt,
		GuestIDs:        b.GuestIDs,
	}
}

func ValidateDateRange(checkInText, checkOutText string, now time.Time) (time.Time, time.Time, string) {
	return daterange.Validate(checkInText, checkOutText, now)
}

func ValidateCreateInput(in CreateBookingArgs, now time.Time) (time.Time, time.Time, string) {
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
