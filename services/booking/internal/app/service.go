package app

import (
	"context"
	"errors"
	"time"

	"booking/shared/platform/daterange"

	"github.com/google/uuid"
)

var (
	ErrGuestCapacityExceeded = errors.New("guest count exceeds room capacity")
	ErrGuestMissing          = errors.New("guest not found")
	ErrHotelService          = errors.New("hotel service unavailable")
	ErrGuestService          = errors.New("guest service unavailable")
	ErrNotFound              = errors.New("not found")
	ErrConflict              = errors.New("booking conflict")
	ErrReferenced            = errors.New("record is referenced")
)

type Store interface {
	List(ctx context.Context) ([]Booking, error)
	Get(ctx context.Context, id uuid.UUID) (Booking, error)
	HasActiveOverlap(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time, now time.Time) (bool, error)
	CreatePending(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, now time.Time) (Booking, error)
	Confirm(ctx context.Context, id uuid.UUID, now time.Time) (Booking, error)
	Cancel(ctx context.Context, id uuid.UUID, now time.Time) (Booking, error)
	Complete(ctx context.Context, id uuid.UUID) (Booking, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type HotelClient interface {
	GetRoom(ctx context.Context, id uuid.UUID) (RoomDetails, error)
}

type GuestClient interface {
	GuestExists(ctx context.Context, id uuid.UUID) (bool, error)
}

type Service struct {
	repo        Store
	hotelClient HotelClient
	guestClient GuestClient
}

func NewService(repo Store, hotelClient HotelClient, guestClient GuestClient) *Service {
	return &Service{repo: repo, hotelClient: hotelClient, guestClient: guestClient}
}

func (s *Service) List(ctx context.Context) ([]Booking, error) {
	return s.repo.List(ctx)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Booking, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Create(ctx context.Context, args CreateBookingArgs, now time.Time) (Booking, error) {
	checkIn, checkOut, msg := ValidateCreateInput(args, now)
	if msg != "" {
		return Booking{}, ValidationError{Message: msg}
	}
	room, err := s.hotelClient.GetRoom(ctx, args.RoomID)
	if errors.Is(err, ErrNotFound) {
		return Booking{}, ErrNotFound
	}
	if err != nil {
		return Booking{}, ErrHotelService
	}
	if len(args.GuestIDs) > room.MaxGuests {
		return Booking{}, ErrGuestCapacityExceeded
	}
	for _, guestID := range args.GuestIDs {
		exists, err := s.guestClient.GuestExists(ctx, guestID)
		if err != nil {
			return Booking{}, ErrGuestService
		}
		if !exists {
			return Booking{}, ErrGuestMissing
		}
	}
	overlap, err := s.repo.HasActiveOverlap(ctx, args.RoomID, checkIn, checkOut, now)
	if err != nil {
		return Booking{}, err
	}
	if overlap {
		return Booking{}, ErrConflict
	}
	total := TotalPriceCents(room.PricePerNightCents, daterange.Nights(checkIn, checkOut))
	return s.repo.CreatePending(ctx, args.RoomID, checkIn, checkOut, total, args.GuestIDs, now)
}

func (s *Service) Availability(ctx context.Context, args CheckAvailabilityArgs, now time.Time) (Availability, error) {
	checkIn, checkOut, msg := ValidateDateRange(args.CheckInDate, args.CheckOutDate, now)
	if msg != "" {
		return Availability{}, ValidationError{Message: msg}
	}
	if args.RoomID == uuid.Nil {
		return Availability{}, ValidationError{Message: "roomId is required"}
	}
	if _, err := s.hotelClient.GetRoom(ctx, args.RoomID); errors.Is(err, ErrNotFound) {
		return Availability{}, ErrNotFound
	} else if err != nil {
		return Availability{}, ErrHotelService
	}
	overlap, err := s.repo.HasActiveOverlap(ctx, args.RoomID, checkIn, checkOut, now)
	if err != nil {
		return Availability{}, err
	}
	return Availability{
		RoomID:       args.RoomID,
		CheckInDate:  args.CheckInDate,
		CheckOutDate: args.CheckOutDate,
		Available:    !overlap,
	}, nil
}

func (s *Service) Confirm(ctx context.Context, id uuid.UUID, now time.Time) (Booking, error) {
	return s.repo.Confirm(ctx, id, now)
}

func (s *Service) Cancel(ctx context.Context, id uuid.UUID, now time.Time) (Booking, error) {
	return s.repo.Cancel(ctx, id, now)
}

func (s *Service) Complete(ctx context.Context, id uuid.UUID) (Booking, error) {
	return s.repo.Complete(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	return s.repo.Delete(ctx, id)
}

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}
