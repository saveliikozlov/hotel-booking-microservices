package rabbitmq

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
)

type coordinatorFuncs struct {
	guestsValidated       func(context.Context, contract.GuestsValidated) error
	guestValidationFailed func(context.Context, contract.GuestValidationFailed) error
	roomReserved          func(context.Context, contract.RoomReserved) error
	roomReservationFailed func(context.Context, contract.RoomReservationFailed) error
	roomReleased          func(context.Context, contract.RoomReleased) error
	notificationSent      func(context.Context, contract.NotificationSent) error
}

func (c coordinatorFuncs) OnGuestsValidated(ctx context.Context, ev contract.GuestsValidated) error {
	return c.guestsValidated(ctx, ev)
}

func (c coordinatorFuncs) OnRoomReserved(ctx context.Context, ev contract.RoomReserved) error {
	return c.roomReserved(ctx, ev)
}

func (c coordinatorFuncs) OnGuestValidationFailed(ctx context.Context, ev contract.GuestValidationFailed) error {
	return c.guestValidationFailed(ctx, ev)
}

func (c coordinatorFuncs) OnRoomReservationFailed(ctx context.Context, ev contract.RoomReservationFailed) error {
	return c.roomReservationFailed(ctx, ev)
}

func (c coordinatorFuncs) OnRoomReleased(ctx context.Context, ev contract.RoomReleased) error {
	return c.roomReleased(ctx, ev)
}

func (c coordinatorFuncs) OnNotificationSent(ctx context.Context, ev contract.NotificationSent) error {
	return c.notificationSent(ctx, ev)
}

func TestDispatchRoutesByEventType(t *testing.T) {
	var got string
	coord := coordinatorFuncs{
		guestsValidated:  func(context.Context, contract.GuestsValidated) error { got = "guests"; return nil },
		roomReserved:     func(context.Context, contract.RoomReserved) error { got = "room"; return nil },
		notificationSent: func(context.Context, contract.NotificationSent) error { got = "notif"; return nil },
	}
	if err := dispatch(context.Background(), coord, contract.EventRoomReserved, []byte(`{"bookingId":"b","reservationId":"r"}`)); err != nil {
		t.Fatal(err)
	}
	if got != "room" {
		t.Fatalf("dispatched to %q", got)
	}
	if err := dispatch(context.Background(), coord, "saga.unknown", []byte(`{}`)); err == nil {
		t.Fatal("unknown type should error so the message is retried or dead-lettered")
	}
}

func TestDispatchRoutesBusinessFailureEvents(t *testing.T) {
	var got []string
	coord := coordinatorFuncs{
		guestValidationFailed: func(context.Context, contract.GuestValidationFailed) error {
			got = append(got, "guest-failed")
			return nil
		},
		roomReservationFailed: func(context.Context, contract.RoomReservationFailed) error {
			got = append(got, "room-failed")
			return nil
		},
	}

	if err := dispatch(context.Background(), coord, contract.EventGuestValidationFailed, []byte(`{"bookingId":"b","missingGuestIds":["g"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := dispatch(context.Background(), coord, contract.EventRoomReservationFailed, []byte(`{"bookingId":"b","code":"room_unavailable","message":"busy"}`)); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "guest-failed" || got[1] != "room-failed" {
		t.Fatalf("routes = %v", got)
	}
}

func TestDispatchRoutesRoomReleased(t *testing.T) {
	var got contract.RoomReleased
	coord := coordinatorFuncs{
		roomReleased: func(_ context.Context, ev contract.RoomReleased) error {
			got = ev
			return nil
		},
	}

	err := dispatch(context.Background(), coord, contract.EventRoomReleased, []byte(`{"bookingId":"b","reservationId":"r"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.BookingID != "b" || got.ReservationID != "r" {
		t.Fatalf("event=%+v", got)
	}
}
