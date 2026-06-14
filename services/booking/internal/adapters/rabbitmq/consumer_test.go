package rabbitmq

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
)

type coordinatorFuncs struct {
	guestsValidated  func(context.Context, contract.GuestsValidated) error
	roomReserved     func(context.Context, contract.RoomReserved) error
	notificationSent func(context.Context, contract.NotificationSent) error
}

func (c coordinatorFuncs) OnGuestsValidated(ctx context.Context, ev contract.GuestsValidated) error {
	return c.guestsValidated(ctx, ev)
}

func (c coordinatorFuncs) OnRoomReserved(ctx context.Context, ev contract.RoomReserved) error {
	return c.roomReserved(ctx, ev)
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
	if err := dispatch(context.Background(), coord, "saga.unknown", []byte(`{}`)); err != nil {
		t.Fatalf("unknown type should not error: %v", err)
	}
}
