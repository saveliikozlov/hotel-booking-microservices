package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/analytics/internal/app"
)

type fakeQuerier struct {
	cities     []app.HotelsByCity
	capacity   []app.HotelCapacity
	roomPrices []app.RoomPriceSummary
	guests     app.GuestsSummary
	booking    app.GuestBookingSummary
	err        error
}

func (f fakeQuerier) HotelsByCity(context.Context) ([]app.HotelsByCity, error) {
	return f.cities, f.err
}

func (f fakeQuerier) HotelCapacity(context.Context) ([]app.HotelCapacity, error) {
	return f.capacity, f.err
}

func (f fakeQuerier) RoomPriceSummary(context.Context) ([]app.RoomPriceSummary, error) {
	return f.roomPrices, f.err
}

func (f fakeQuerier) GuestsSummary(context.Context) (app.GuestsSummary, error) {
	return f.guests, f.err
}

func (f fakeQuerier) GuestBookingSummary(_ context.Context, guestID string) (app.GuestBookingSummary, error) {
	result := f.booking
	result.GuestID = guestID
	return result, f.err
}

func TestServiceReturnsHotelsByCity(t *testing.T) {
	want := []app.HotelsByCity{{City: "Kyiv", HotelCount: 2}}
	svc := app.NewService(fakeQuerier{cities: want})

	got, err := svc.HotelsByCity(context.Background())
	if err != nil {
		t.Fatalf("HotelsByCity: %v", err)
	}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestServiceReturnsHotelCapacity(t *testing.T) {
	want := []app.HotelCapacity{{HotelID: "h1", HotelName: "Grand", City: "Kyiv", RoomCount: 3, TotalCapacity: 9}}
	svc := app.NewService(fakeQuerier{capacity: want})

	got, err := svc.HotelCapacity(context.Background())
	if err != nil {
		t.Fatalf("HotelCapacity: %v", err)
	}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestServiceReturnsRoomPriceSummary(t *testing.T) {
	want := []app.RoomPriceSummary{{RoomType: "Double", RoomCount: 2, MinPriceCents: 9000, MaxPriceCents: 12000, AveragePriceCents: 10500}}
	svc := app.NewService(fakeQuerier{roomPrices: want})

	got, err := svc.RoomPriceSummary(context.Background())
	if err != nil {
		t.Fatalf("RoomPriceSummary: %v", err)
	}
	if len(got) != 1 || got[0] != want[0] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestServiceReturnsGuestsSummary(t *testing.T) {
	want := app.GuestsSummary{TotalGuests: 2, GuestsCreatedLast30Days: 1, UniqueEmailDomains: 2}
	svc := app.NewService(fakeQuerier{guests: want})

	got, err := svc.GuestsSummary(context.Background())
	if err != nil {
		t.Fatalf("GuestsSummary: %v", err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestServiceReturnsGuestBookingSummary(t *testing.T) {
	want := app.GuestBookingSummary{CompletedBookings: 3, CancelledBookings: 1, RecentBookings: 1}
	svc := app.NewService(fakeQuerier{booking: want})

	got, err := svc.GuestBookingSummary(context.Background(), "guest-1")
	if err != nil {
		t.Fatalf("GuestBookingSummary: %v", err)
	}
	want.GuestID = "guest-1"
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestServicePropagatesError(t *testing.T) {
	svc := app.NewService(fakeQuerier{err: errors.New("clickhouse down")})

	if _, err := svc.HotelsByCity(context.Background()); err == nil {
		t.Fatal("HotelsByCity: expected error")
	}
	if _, err := svc.HotelCapacity(context.Background()); err == nil {
		t.Fatal("HotelCapacity: expected error")
	}
	if _, err := svc.RoomPriceSummary(context.Background()); err == nil {
		t.Fatal("RoomPriceSummary: expected error")
	}
	if _, err := svc.GuestsSummary(context.Background()); err == nil {
		t.Fatal("GuestsSummary: expected error")
	}
	if _, err := svc.GuestBookingSummary(context.Background(), "guest-1"); err == nil {
		t.Fatal("GuestBookingSummary: expected error")
	}
}
