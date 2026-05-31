package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/google/uuid"
)

var fixedNow = time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC)

func fixedClock() time.Time { return fixedNow }

func TestServiceCreateRejectsCapacityBeforeGuestLookups(t *testing.T) {
	roomID := uuid.New()
	guestIDs := []uuid.UUID{uuid.New(), uuid.New()}
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 1}}
	guests := &countingGuestClient{missing: nil}
	m, _ := NewMetrics()
	svc := NewService(repo, hotel, guests, fixedClock, m)

	_, err := svc.Create(context.Background(), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     guestIDs,
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if !errors.Is(err, ErrGuestCapacityExceeded) {
		t.Fatalf("error = %v, want ErrGuestCapacityExceeded", err)
	}
	if guests.calls != 0 {
		t.Fatalf("guest calls = %d, want 0", guests.calls)
	}
}

func TestServiceCreatePersistsPendingBooking(t *testing.T) {
	roomID := uuid.New()
	guestID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 2}}
	guests := &countingGuestClient{missing: nil}
	m, _ := NewMetrics()
	svc := NewService(repo, hotel, guests, fixedClock, m)

	created, err := svc.Create(context.Background(), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{guestID},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if created.TotalPriceCents != 20000 {
		t.Fatalf("total = %d, want 20000", created.TotalPriceCents)
	}
	if repo.createdGuestIDs[0] != guestID {
		t.Fatalf("guest id = %s, want %s", repo.createdGuestIDs[0], guestID)
	}
}

func TestServiceAvailabilityReturnsNotFoundForUnknownRoom(t *testing.T) {
	roomID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{err: ErrNotFound}
	guests := &countingGuestClient{missing: nil}
	m, _ := NewMetrics()
	svc := NewService(repo, hotel, guests, fixedClock, m)

	_, err := svc.Availability(context.Background(), CheckAvailabilityArgs{
		RoomID:       roomID,
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestServiceAvailabilityReturnsUnavailableForOverlap(t *testing.T) {
	roomID := uuid.New()
	repo := &fakeBookingCreator{overlap: true}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 2}}
	guests := &countingGuestClient{missing: nil}
	m, _ := NewMetrics()
	svc := NewService(repo, hotel, guests, fixedClock, m)

	result, err := svc.Availability(context.Background(), CheckAvailabilityArgs{
		RoomID:       roomID,
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if err != nil {
		t.Fatalf("Availability error = %v", err)
	}
	if result.Available {
		t.Fatal("available = true, want false")
	}
}

type fakeBookingCreator struct {
	overlap         bool
	createdGuestIDs []uuid.UUID
}

func (f *fakeBookingCreator) List(context.Context, pagination.Page) ([]Booking, error) {
	return nil, nil
}

func (f *fakeBookingCreator) Get(context.Context, uuid.UUID) (Booking, error) {
	return Booking{}, nil
}

func (f *fakeBookingCreator) HasActiveOverlap(context.Context, uuid.UUID, time.Time, time.Time, time.Time) (bool, error) {
	return f.overlap, nil
}

func (f *fakeBookingCreator) CreatePending(_ context.Context, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, _ time.Time) (Booking, error) {
	f.createdGuestIDs = guestIDs
	return Booking{
		ID:              uuid.New(),
		RoomID:          roomID,
		CheckInDate:     daterange.Format(checkIn),
		CheckOutDate:    daterange.Format(checkOut),
		Status:          StatusPending,
		TotalPriceCents: totalPriceCents,
		GuestIDs:        guestIDs,
	}, nil
}

func (f *fakeBookingCreator) Confirm(context.Context, uuid.UUID, time.Time) (Booking, error) {
	return Booking{}, nil
}

func (f *fakeBookingCreator) Cancel(context.Context, uuid.UUID, time.Time) (Booking, error) {
	return Booking{}, nil
}

func (f *fakeBookingCreator) Complete(context.Context, uuid.UUID) (Booking, error) {
	return Booking{}, nil
}

func (f *fakeBookingCreator) Delete(context.Context, uuid.UUID) error {
	return nil
}

type countingGuestClient struct {
	missing []uuid.UUID
	calls   int
}

func (f *countingGuestClient) MissingGuests(_ context.Context, _ []uuid.UUID) ([]uuid.UUID, error) {
	f.calls++
	return f.missing, nil
}

type fakeHotelClient struct {
	room RoomDetails
	err  error
}

func (f fakeHotelClient) GetRoom(context.Context, uuid.UUID) (RoomDetails, error) {
	return f.room, f.err
}
