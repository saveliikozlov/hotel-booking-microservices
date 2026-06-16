package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"github.com/google/uuid"
)

type SagaState string

const (
	SagaValidatingGuests                 SagaState = "ValidatingGuests"
	SagaReservingRoom                    SagaState = "ReservingRoom"
	SagaSendingNotification              SagaState = "SendingNotification"
	SagaCompleted                        SagaState = "Completed"
	SagaCompensating                     SagaState = "Compensating"
	SagaCancelled                        SagaState = "Cancelled"
	SagaCompletedWithNotificationFailure SagaState = "CompletedWithNotificationFailure"
	forcedConfirmationFailureReason                = "forced_confirmation_failure"
)

type Saga struct {
	BookingID                uuid.UUID
	CorrelationID            string
	State                    SagaState
	ReservationID            *uuid.UUID
	ForceConfirmationFailure bool
	FailureReason            *string
	Version                  int
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

type SagaView struct {
	State         SagaState `json:"state"`
	CorrelationID string    `json:"correlationId"`
	FailureReason *string   `json:"cancellationReason,omitempty"`
}

type OutboxCommand struct {
	EventType  string
	Exchange   string
	RoutingKey string
	Payload    []byte
}

type SagaStep struct {
	NextState     SagaState
	ReservationID *uuid.UUID
	BookingStatus *Status
	FailureReason *string
	Outbox        []OutboxCommand
}

type SagaAdvanceResult struct {
	Advanced      bool
	Duplicate     bool
	PreviousState SagaState
	NextState     SagaState
	Step          SagaStep
	StartedAt     time.Time
	StepStartedAt time.Time
	AdvancedAt    time.Time
}

type SagaRepository interface {
	Advance(ctx context.Context, messageID uuid.UUID, messageType string, bookingID uuid.UUID, decide func(Saga, Booking) (SagaStep, bool, error)) (SagaAdvanceResult, error)
}

func reserveRoomCommand(b Booking) (OutboxCommand, error) {
	payload, err := json.Marshal(contract.ReserveRoom{
		BookingID:    b.ID.String(),
		RoomID:       b.RoomID.String(),
		CheckInDate:  b.CheckInDate,
		CheckOutDate: b.CheckOutDate,
		GuestCount:   len(b.GuestIDs),
	})
	if err != nil {
		return OutboxCommand{}, err
	}
	return OutboxCommand{
		EventType:  contract.EventReserveRoom,
		Exchange:   contract.SagaExchange,
		RoutingKey: contract.EventReserveRoom,
		Payload:    payload,
	}, nil
}

func bookingConfirmedCommand(b Booking) (OutboxCommand, error) {
	guestIDs := make([]string, len(b.GuestIDs))
	for i, g := range b.GuestIDs {
		guestIDs[i] = g.String()
	}
	payload, err := json.Marshal(contract.BookingConfirmed{
		BookingID:       b.ID.String(),
		RoomID:          b.RoomID.String(),
		CheckInDate:     b.CheckInDate,
		CheckOutDate:    b.CheckOutDate,
		GuestIDs:        guestIDs,
		TotalPriceCents: b.TotalPriceCents,
	})
	if err != nil {
		return OutboxCommand{}, err
	}
	return OutboxCommand{
		EventType:  contract.EventBookingConfirmed,
		Exchange:   contract.SagaExchange,
		RoutingKey: contract.EventBookingConfirmed,
		Payload:    payload,
	}, nil
}

func releaseRoomCommand(bookingID, reservationID uuid.UUID, reason string) (OutboxCommand, error) {
	payload, err := json.Marshal(contract.ReleaseRoom{
		BookingID:     bookingID.String(),
		ReservationID: reservationID.String(),
		Reason:        reason,
	})
	if err != nil {
		return OutboxCommand{}, err
	}
	return OutboxCommand{
		EventType:  contract.EventReleaseRoom,
		Exchange:   contract.SagaExchange,
		RoutingKey: contract.EventReleaseRoom,
		Payload:    payload,
	}, nil
}

func decideGuestsValidated(s Saga, b Booking, _ contract.GuestsValidated) (SagaStep, bool, error) {
	if s.State != SagaValidatingGuests {
		return SagaStep{}, false, nil
	}
	cmd, err := reserveRoomCommand(b)
	if err != nil {
		return SagaStep{}, false, err
	}
	return SagaStep{NextState: SagaReservingRoom, Outbox: []OutboxCommand{cmd}}, true, nil
}

func decideGuestValidationFailed(s Saga, _ Booking, ev contract.GuestValidationFailed) (SagaStep, bool, error) {
	if s.State != SagaValidatingGuests {
		return SagaStep{}, false, nil
	}
	reason := "guest_validation_failed"
	if len(ev.MissingGuestIDs) > 0 {
		reason += ": missing guest IDs: " + strings.Join(ev.MissingGuestIDs, ", ")
	}
	cancelled := StatusCancelled
	return SagaStep{
		NextState:     SagaCancelled,
		BookingStatus: &cancelled,
		FailureReason: &reason,
	}, true, nil
}

func decideRoomReserved(s Saga, b Booking, ev contract.RoomReserved) (SagaStep, bool, error) {
	if s.State != SagaReservingRoom {
		return SagaStep{}, false, nil
	}
	resID, err := uuid.Parse(ev.ReservationID)
	if err != nil {
		return SagaStep{}, false, err
	}
	if s.ForceConfirmationFailure {
		cmd, err := releaseRoomCommand(b.ID, resID, forcedConfirmationFailureReason)
		if err != nil {
			return SagaStep{}, false, err
		}
		cancelling := StatusCancelling
		reason := forcedConfirmationFailureReason
		return SagaStep{
			NextState:     SagaCompensating,
			ReservationID: &resID,
			BookingStatus: &cancelling,
			FailureReason: &reason,
			Outbox:        []OutboxCommand{cmd},
		}, true, nil
	}
	cmd, err := bookingConfirmedCommand(b)
	if err != nil {
		return SagaStep{}, false, err
	}
	confirmed := StatusConfirmed
	return SagaStep{
		NextState:     SagaSendingNotification,
		ReservationID: &resID,
		BookingStatus: &confirmed,
		Outbox:        []OutboxCommand{cmd},
	}, true, nil
}

func decideRoomReservationFailed(s Saga, _ Booking, ev contract.RoomReservationFailed) (SagaStep, bool, error) {
	if s.State != SagaReservingRoom {
		return SagaStep{}, false, nil
	}
	reason := ev.Code
	if reason == "" {
		reason = "room_reservation_failed"
	}
	if ev.Message != "" {
		reason = fmt.Sprintf("%s: %s", reason, ev.Message)
	}
	cancelled := StatusCancelled
	return SagaStep{
		NextState:     SagaCancelled,
		BookingStatus: &cancelled,
		FailureReason: &reason,
	}, true, nil
}

func decideRoomReleased(s Saga, _ Booking, ev contract.RoomReleased) (SagaStep, bool, error) {
	if s.State != SagaCompensating {
		return SagaStep{}, false, nil
	}
	if s.ReservationID == nil {
		return SagaStep{}, false, fmt.Errorf("compensating saga has no reservation ID")
	}
	releasedID, err := uuid.Parse(ev.ReservationID)
	if err != nil {
		return SagaStep{}, false, fmt.Errorf("invalid released reservation ID: %w", err)
	}
	if releasedID != *s.ReservationID {
		return SagaStep{}, false, fmt.Errorf("released reservation %s does not match saga reservation %s", releasedID, *s.ReservationID)
	}
	cancelled := StatusCancelled
	return SagaStep{
		NextState:     SagaCancelled,
		BookingStatus: &cancelled,
	}, true, nil
}

func decideNotificationSent(s Saga, _ Booking, _ contract.NotificationSent) (SagaStep, bool, error) {
	if s.State != SagaSendingNotification {
		return SagaStep{}, false, nil
	}
	return SagaStep{NextState: SagaCompleted}, true, nil
}
