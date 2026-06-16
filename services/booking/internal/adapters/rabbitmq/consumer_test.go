package rabbitmq

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
)

type coordinatorFuncs struct {
	guestsValidated       func(context.Context, uuid.UUID, contract.GuestsValidated) error
	guestValidationFailed func(context.Context, uuid.UUID, contract.GuestValidationFailed) error
	roomReserved          func(context.Context, uuid.UUID, contract.RoomReserved) error
	roomReservationFailed func(context.Context, uuid.UUID, contract.RoomReservationFailed) error
	roomReleased          func(context.Context, uuid.UUID, contract.RoomReleased) error
	notificationSent      func(context.Context, uuid.UUID, contract.NotificationSent) error
}

func (c coordinatorFuncs) OnGuestsValidated(ctx context.Context, messageID uuid.UUID, ev contract.GuestsValidated) error {
	return c.guestsValidated(ctx, messageID, ev)
}

func (c coordinatorFuncs) OnRoomReserved(ctx context.Context, messageID uuid.UUID, ev contract.RoomReserved) error {
	return c.roomReserved(ctx, messageID, ev)
}

func (c coordinatorFuncs) OnGuestValidationFailed(ctx context.Context, messageID uuid.UUID, ev contract.GuestValidationFailed) error {
	return c.guestValidationFailed(ctx, messageID, ev)
}

func (c coordinatorFuncs) OnRoomReservationFailed(ctx context.Context, messageID uuid.UUID, ev contract.RoomReservationFailed) error {
	return c.roomReservationFailed(ctx, messageID, ev)
}

func (c coordinatorFuncs) OnRoomReleased(ctx context.Context, messageID uuid.UUID, ev contract.RoomReleased) error {
	return c.roomReleased(ctx, messageID, ev)
}

func (c coordinatorFuncs) OnNotificationSent(ctx context.Context, messageID uuid.UUID, ev contract.NotificationSent) error {
	return c.notificationSent(ctx, messageID, ev)
}

func TestDispatchRoutesByEventType(t *testing.T) {
	messageID := uuid.New()
	var got string
	var gotMessageID uuid.UUID
	coord := coordinatorFuncs{
		guestsValidated: func(context.Context, uuid.UUID, contract.GuestsValidated) error { got = "guests"; return nil },
		roomReserved: func(_ context.Context, id uuid.UUID, _ contract.RoomReserved) error {
			got = "room"
			gotMessageID = id
			return nil
		},
		notificationSent: func(context.Context, uuid.UUID, contract.NotificationSent) error { got = "notif"; return nil },
	}
	if err := dispatch(context.Background(), coord, messageID, contract.EventRoomReserved, []byte(`{"bookingId":"b","reservationId":"r"}`)); err != nil {
		t.Fatal(err)
	}
	if got != "room" {
		t.Fatalf("dispatched to %q", got)
	}
	if gotMessageID != messageID {
		t.Fatalf("message id = %s, want %s", gotMessageID, messageID)
	}
	if err := dispatch(context.Background(), coord, uuid.New(), "saga.unknown", []byte(`{}`)); err == nil {
		t.Fatal("unknown type should error so the message is retried or dead-lettered")
	}
}

func TestDispatchRoutesBusinessFailureEvents(t *testing.T) {
	var got []string
	coord := coordinatorFuncs{
		guestValidationFailed: func(context.Context, uuid.UUID, contract.GuestValidationFailed) error {
			got = append(got, "guest-failed")
			return nil
		},
		roomReservationFailed: func(context.Context, uuid.UUID, contract.RoomReservationFailed) error {
			got = append(got, "room-failed")
			return nil
		},
	}

	if err := dispatch(context.Background(), coord, uuid.New(), contract.EventGuestValidationFailed, []byte(`{"bookingId":"b","missingGuestIds":["g"]}`)); err != nil {
		t.Fatal(err)
	}
	if err := dispatch(context.Background(), coord, uuid.New(), contract.EventRoomReservationFailed, []byte(`{"bookingId":"b","code":"room_unavailable","message":"busy"}`)); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "guest-failed" || got[1] != "room-failed" {
		t.Fatalf("routes = %v", got)
	}
}

func TestDispatchRoutesRoomReleased(t *testing.T) {
	var got contract.RoomReleased
	coord := coordinatorFuncs{
		roomReleased: func(_ context.Context, _ uuid.UUID, ev contract.RoomReleased) error {
			got = ev
			return nil
		},
	}

	err := dispatch(context.Background(), coord, uuid.New(), contract.EventRoomReleased, []byte(`{"bookingId":"b","reservationId":"r"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.BookingID != "b" || got.ReservationID != "r" {
		t.Fatalf("event=%+v", got)
	}
}
