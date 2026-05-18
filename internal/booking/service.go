package booking

import (
	"context"
	"errors"
	"time"

	"booking/internal/platform/daterange"
	"github.com/google/uuid"
)

var (
	ErrGuestCapacityExceeded = errors.New("guest count exceeds room capacity")
	ErrGuestMissing          = errors.New("guest not found")
	ErrHotelService          = errors.New("hotel service unavailable")
	ErrGuestService          = errors.New("guest service unavailable")
)

type BookingCreator interface {
	HasActiveOverlap(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time, now time.Time) (bool, error)
	CreatePending(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, now time.Time) (Booking, error)
}

type Service struct {
	repo        BookingCreator
	hotelClient HotelClient
	guestClient GuestClient
}

func NewService(repo BookingCreator, hotelClient HotelClient, guestClient GuestClient) *Service {
	return &Service{repo: repo, hotelClient: hotelClient, guestClient: guestClient}
}

func (s *Service) Create(ctx context.Context, input CreateInput, now time.Time) (Booking, error) {
	checkIn, checkOut, msg := ValidateCreateInput(input, now)
	if msg != "" {
		return Booking{}, ValidationError{Message: msg}
	}
	room, err := s.hotelClient.GetRoom(ctx, input.RoomID)
	if errors.Is(err, ErrNotFound) {
		return Booking{}, ErrNotFound
	}
	if err != nil {
		return Booking{}, ErrHotelService
	}
	if len(input.GuestIDs) > room.MaxGuests {
		return Booking{}, ErrGuestCapacityExceeded
	}
	for _, guestID := range input.GuestIDs {
		exists, err := s.guestClient.GuestExists(ctx, guestID)
		if err != nil {
			return Booking{}, ErrGuestService
		}
		if !exists {
			return Booking{}, ErrGuestMissing
		}
	}
	overlap, err := s.repo.HasActiveOverlap(ctx, input.RoomID, checkIn, checkOut, now)
	if err != nil {
		return Booking{}, err
	}
	if overlap {
		return Booking{}, ErrConflict
	}
	total := TotalPriceCents(room.PricePerNightCents, daterange.Nights(checkIn, checkOut))
	return s.repo.CreatePending(ctx, input.RoomID, checkIn, checkOut, total, input.GuestIDs, now)
}

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}
