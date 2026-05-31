package app

import (
	"context"
	"errors"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/clock"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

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
	List(ctx context.Context, page pagination.Page) ([]Booking, error)
	Get(ctx context.Context, id uuid.UUID) (Booking, error)
	HasActiveOverlap(ctx context.Context, roomID uuid.UUID, checkIn, checkOut, now time.Time) (bool, error)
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
	MissingGuests(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
}

type Service struct {
	repo        Store
	hotelClient HotelClient
	guestClient GuestClient
	clock       clock.Clock
	metrics     Metrics
}

func NewService(repo Store, hotelClient HotelClient, guestClient GuestClient, clk clock.Clock, m Metrics) *Service {
	if clk == nil {
		clk = clock.System()
	}
	return &Service{repo: repo, hotelClient: hotelClient, guestClient: guestClient, clock: clk, metrics: m}
}

func (s *Service) List(ctx context.Context, page pagination.Page) ([]Booking, error) {
	return s.repo.List(ctx, page)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Booking, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Create(ctx context.Context, args CreateBookingArgs) (Booking, error) {
	now := s.clock()
	checkIn, checkOut, msg := ValidateCreateInput(args, now)
	if msg != "" {
		return Booking{}, ValidationError{Message: msg}
	}
	// Bound downstream calls so retries can't outlive the server write timeout.
	downstreamCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	room, err := s.hotelClient.GetRoom(downstreamCtx, args.RoomID)
	if errors.Is(err, ErrNotFound) {
		return Booking{}, ErrNotFound
	}
	if err != nil {
		correlation.Logger(ctx).ErrorContext(ctx, "hotel service unavailable", "room_id", args.RoomID.String(), "error", err)
		return Booking{}, ErrHotelService
	}
	if len(args.GuestIDs) > room.MaxGuests {
		correlation.Logger(ctx).WarnContext(ctx, "guest capacity exceeded", "room_id", args.RoomID.String(), "guest_count", len(args.GuestIDs), "max_guests", room.MaxGuests)
		return Booking{}, ErrGuestCapacityExceeded
	}
	missing, err := s.guestClient.MissingGuests(downstreamCtx, args.GuestIDs)
	if err != nil {
		correlation.Logger(ctx).ErrorContext(ctx, "guest service unavailable", "error", err)
		return Booking{}, ErrGuestService
	}
	if len(missing) > 0 {
		return Booking{}, ErrGuestMissing
	}
	total := TotalPriceCents(room.PricePerNightCents, daterange.Nights(checkIn, checkOut))
	booking, err := s.repo.CreatePending(ctx, args.RoomID, checkIn, checkOut, total, args.GuestIDs, now)
	if err != nil {
		correlation.Logger(ctx).ErrorContext(ctx, "create booking failed", "room_id", args.RoomID.String(), "error", err)
		return Booking{}, err
	}
	correlation.Logger(ctx).InfoContext(ctx, "booking created", "booking_id", booking.ID.String(), "room_id", booking.RoomID.String())
	s.metrics.BookingsCreated.Add(ctx, 1)
	s.metrics.BookingPriceCents.Record(ctx, int64(booking.TotalPriceCents))
	return booking, nil
}

// Availability checks whether a room has no active overlapping bookings for the
// given date range. The result is advisory — it may be stale by the time a
// booking is created. POST /api/bookings is the authoritative availability check.
func (s *Service) Availability(ctx context.Context, args CheckAvailabilityArgs) (Availability, error) {
	now := s.clock()
	checkIn, checkOut, msg := ValidateDateRange(args.CheckInDate, args.CheckOutDate, now)
	if msg != "" {
		return Availability{}, ValidationError{Message: msg}
	}
	if args.RoomID == uuid.Nil {
		return Availability{}, ValidationError{Message: "roomId is required"}
	}
	downstreamCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, err := s.hotelClient.GetRoom(downstreamCtx, args.RoomID); errors.Is(err, ErrNotFound) {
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

func (s *Service) Confirm(ctx context.Context, id uuid.UUID) (Booking, error) {
	booking, err := s.repo.Confirm(ctx, id, s.clock())
	if err != nil {
		return Booking{}, err
	}
	correlation.Logger(ctx).InfoContext(ctx, "booking confirmed", "booking_id", booking.ID.String(), "room_id", booking.RoomID.String())
	s.metrics.BookingsConfirmed.Add(ctx, 1)
	return booking, nil
}

func (s *Service) Cancel(ctx context.Context, id uuid.UUID) (Booking, error) {
	booking, err := s.repo.Cancel(ctx, id, s.clock())
	if err != nil {
		return Booking{}, err
	}
	correlation.Logger(ctx).InfoContext(ctx, "booking canceled", "booking_id", booking.ID.String(), "room_id", booking.RoomID.String())
	return booking, nil
}

func (s *Service) Complete(ctx context.Context, id uuid.UUID) (Booking, error) {
	booking, err := s.repo.Complete(ctx, id)
	if err != nil {
		return Booking{}, err
	}
	correlation.Logger(ctx).InfoContext(ctx, "booking completed", "booking_id", booking.ID.String(), "room_id", booking.RoomID.String())
	return booking, nil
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
