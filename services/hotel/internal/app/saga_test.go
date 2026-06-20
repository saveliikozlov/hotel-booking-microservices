package app

import (
	"context"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
)

type fakeSagaStore struct {
	reserve ReserveRoomCommand
	release ReleaseRoomCommand
}

func (f *fakeSagaStore) ReserveRoom(_ context.Context, command ReserveRoomCommand) error {
	f.reserve = command
	return nil
}

func (f *fakeSagaStore) ReleaseRoom(_ context.Context, command ReleaseRoomCommand) error {
	f.release = command
	return nil
}

func TestSagaHandlerParsesReserveRoomCommand(t *testing.T) {
	store := &fakeSagaStore{}
	handler := NewSagaHandler(store)
	messageID := uuid.New()
	bookingID := uuid.New()
	roomID := uuid.New()

	err := handler.OnReserveRoom(context.Background(), messageID, contract.ReserveRoom{
		BookingID: bookingID.String(), RoomID: roomID.String(),
		CheckInDate: "2099-06-01", CheckOutDate: "2099-06-03", GuestCount: 2,
	})
	if err != nil {
		t.Fatalf("OnReserveRoom: %v", err)
	}
	if store.reserve.MessageID != messageID || store.reserve.BookingID != bookingID || store.reserve.RoomID != roomID || store.reserve.GuestCount != 2 {
		t.Fatalf("command = %+v", store.reserve)
	}
	if !store.reserve.CheckIn.Equal(time.Date(2099, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("check-in = %v", store.reserve.CheckIn)
	}
}

func TestSagaHandlerRejectsInvalidDateRange(t *testing.T) {
	handler := NewSagaHandler(&fakeSagaStore{})
	err := handler.OnReserveRoom(context.Background(), uuid.New(), contract.ReserveRoom{
		BookingID: uuid.NewString(), RoomID: uuid.NewString(),
		CheckInDate: "2099-06-03", CheckOutDate: "2099-06-01", GuestCount: 1,
	})
	if err == nil {
		t.Fatal("expected invalid date range error")
	}
}

func TestSagaHandlerParsesReleaseRoomCommand(t *testing.T) {
	store := &fakeSagaStore{}
	handler := NewSagaHandler(store)
	messageID := uuid.New()
	bookingID := uuid.New()
	reservationID := uuid.New()

	err := handler.OnReleaseRoom(context.Background(), messageID, contract.ReleaseRoom{
		BookingID: bookingID.String(), ReservationID: reservationID.String(), Reason: "forced_confirmation_failure",
	})
	if err != nil {
		t.Fatalf("OnReleaseRoom: %v", err)
	}
	if store.release.MessageID != messageID || store.release.BookingID != bookingID || store.release.ReservationID != reservationID {
		t.Fatalf("command = %+v", store.release)
	}
}
