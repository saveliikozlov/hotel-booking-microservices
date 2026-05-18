package booking

import (
	"context"
	"errors"
	"testing"
	"time"

	"booking/internal/platform/daterange"
	"github.com/google/uuid"
)

func TestServiceCreateRejectsCapacityBeforeGuestLookups(t *testing.T) {
	roomID := uuid.New()
	guestIDs := []uuid.UUID{uuid.New(), uuid.New()}
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 1}}
	guests := &countingGuestClient{exists: true}
	svc := NewService(repo, hotel, guests)

	_, err := svc.Create(context.Background(), CreateInput{
		RoomID:       roomID,
		GuestIDs:     guestIDs,
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	}, time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC))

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
	guests := &countingGuestClient{exists: true}
	svc := NewService(repo, hotel, guests)

	created, err := svc.Create(context.Background(), CreateInput{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{guestID},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	}, time.Date(2026, 5, 18, 12, 0, 0, 0, time.UTC))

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

type fakeBookingCreator struct {
	overlap         bool
	createdGuestIDs []uuid.UUID
}

func (f *fakeBookingCreator) HasActiveOverlap(context.Context, uuid.UUID, time.Time, time.Time, time.Time) (bool, error) {
	return f.overlap, nil
}

func (f *fakeBookingCreator) CreatePending(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, now time.Time) (Booking, error) {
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

type countingGuestClient struct {
	exists bool
	calls  int
}

func (f *countingGuestClient) GuestExists(context.Context, uuid.UUID) (bool, error) {
	f.calls++
	return f.exists, nil
}
