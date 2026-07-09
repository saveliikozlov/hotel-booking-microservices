package app

import (
	"context"
	"errors"
	"time"

	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/clock"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/daterange"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/google/uuid"
)

var (
	ErrGuestCapacityExceeded  = errors.New("guest count exceeds room capacity")
	ErrGuestMissing           = errors.New("guest not found")
	ErrRoomReplicaUnavailable = errors.New("room replica unavailable")
	ErrNotFound               = errors.New("not found")
	ErrConflict               = errors.New("booking conflict")
	ErrReferenced             = errors.New("record is referenced")
	ErrForbidden              = errors.New("forbidden")
	ErrUnauthenticated        = errors.New("authentication is required")
	ErrPrepaymentRequired     = errors.New("prepayment required")
	ErrGuestScoreDeclined     = errors.New("guest score declined")
	ErrGuestScoreUnavailable  = errors.New("guest score unavailable")
)

type Store interface {
	List(ctx context.Context, page pagination.Page) ([]Booking, error)
	ListByOwner(ctx context.Context, ownerSubject string, page pagination.Page) ([]Booking, error)
	Get(ctx context.Context, id uuid.UUID) (Booking, error)
	GetWithSaga(ctx context.Context, id uuid.UUID) (Booking, *SagaView, error)
	HasActiveOverlap(ctx context.Context, roomID uuid.UUID, checkIn, checkOut time.Time) (bool, error)
	CreatePendingSaga(ctx context.Context, ownerSubject string, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, forceConfirmationFailure bool, now time.Time) (Booking, error)
	Cancel(ctx context.Context, id uuid.UUID, now time.Time) (Booking, error)
	Complete(ctx context.Context, id uuid.UUID) (Booking, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type RoomReader interface {
	GetRoom(ctx context.Context, id uuid.UUID) (RoomDetails, error)
}

type GuestScoreEvaluator interface {
	Evaluate(ctx context.Context, guestID, roomID uuid.UUID, guestCount, nights int) (GuestScoreEvaluation, error)
}

type GuestScoreEvaluation struct {
	GuestID  uuid.UUID
	Score    int
	Decision string
}

type Service struct {
	repo                Store
	sagas               SagaRepository
	roomReader          RoomReader
	guestScoreEvaluator GuestScoreEvaluator
	clock               clock.Clock
	metrics             Metrics
}

func NewService(repo Store, sagas SagaRepository, roomReader RoomReader, guestScoreEvaluator GuestScoreEvaluator, clk clock.Clock, m Metrics) *Service {
	if clk == nil {
		clk = clock.System()
	}
	return &Service{repo: repo, sagas: sagas, roomReader: roomReader, guestScoreEvaluator: guestScoreEvaluator, clock: clk, metrics: m}
}

func (s *Service) List(ctx context.Context, page pagination.Page) ([]Booking, error) {
	ownerSubject, err := callerSubject(ctx)
	if err != nil {
		return nil, err
	}
	return s.repo.ListByOwner(ctx, ownerSubject, page)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Booking, error) {
	ownerSubject, err := callerSubject(ctx)
	if err != nil {
		return Booking{}, err
	}
	booking, err := s.repo.Get(ctx, id)
	if err != nil {
		return Booking{}, err
	}
	if booking.OwnerSubject != ownerSubject {
		return Booking{}, ErrForbidden
	}
	return booking, nil
}

func (s *Service) GetView(ctx context.Context, id uuid.UUID) (Booking, *SagaView, error) {
	ownerSubject, err := callerSubject(ctx)
	if err != nil {
		return Booking{}, nil, err
	}
	booking, saga, err := s.repo.GetWithSaga(ctx, id)
	if err != nil {
		return Booking{}, nil, err
	}
	if booking.OwnerSubject != ownerSubject {
		return Booking{}, nil, ErrForbidden
	}
	return booking, saga, nil
}

func (s *Service) Create(ctx context.Context, args CreateBookingArgs) (Booking, error) {
	ownerSubject, err := callerSubject(ctx)
	if err != nil {
		return Booking{}, err
	}
	now := s.clock()
	checkIn, checkOut, msg := ValidateCreateInput(args, now)
	if msg != "" {
		return Booking{}, ValidationError{Message: msg}
	}
	room, err := s.roomReader.GetRoom(ctx, args.RoomID)
	if errors.Is(err, ErrNotFound) {
		return Booking{}, ErrNotFound
	}
	if err != nil {
		correlation.Logger(ctx).ErrorContext(ctx, "room replica unavailable", "room_id", args.RoomID.String(), "error", err)
		return Booking{}, errors.Join(ErrRoomReplicaUnavailable, err)
	}
	if len(args.GuestIDs) > room.MaxGuests {
		correlation.Logger(ctx).WarnContext(ctx, "guest capacity exceeded", "room_id", args.RoomID.String(), "guest_count", len(args.GuestIDs), "max_guests", room.MaxGuests)
		return Booking{}, ErrGuestCapacityExceeded
	}
	nights := daterange.Nights(checkIn, checkOut)
	if s.guestScoreEvaluator != nil {
		evaluation, err := s.guestScoreEvaluator.Evaluate(ctx, args.GuestIDs[0], args.RoomID, len(args.GuestIDs), nights)
		if err != nil {
			correlation.Logger(ctx).WarnContext(ctx, "guest score unavailable", "guest_id", args.GuestIDs[0].String(), "error", err)
			return Booking{}, errors.Join(ErrGuestScoreUnavailable, err)
		}
		switch evaluation.Decision {
		case "approved":
		case "prepayment_required":
			correlation.Logger(ctx).InfoContext(ctx, "guest score requires prepayment", "guest_id", args.GuestIDs[0].String(), "score", evaluation.Score)
			return Booking{}, ErrPrepaymentRequired
		default:
			correlation.Logger(ctx).InfoContext(ctx, "guest score declined booking", "guest_id", args.GuestIDs[0].String(), "score", evaluation.Score, "decision", evaluation.Decision)
			return Booking{}, ErrGuestScoreDeclined
		}
	}
	total := TotalPriceCents(room.PricePerNightCents, nights)
	booking, err := s.repo.CreatePendingSaga(ctx, ownerSubject, args.RoomID, checkIn, checkOut, total, args.GuestIDs, args.ForceConfirmationFailure, now)
	if err != nil {
		correlation.Logger(ctx).ErrorContext(ctx, "create booking failed", "room_id", args.RoomID.String(), "error", err)
		return Booking{}, err
	}
	correlation.Logger(ctx).InfoContext(ctx, "booking saga started", "booking_id", booking.ID.String(), "room_id", booking.RoomID.String())
	s.metrics.BookingsCreated.Add(ctx, 1)
	s.metrics.BookingPriceCents.Record(ctx, int64(booking.TotalPriceCents))
	s.metrics.AddSagaStarted(ctx)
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
	if _, err := s.roomReader.GetRoom(ctx, args.RoomID); errors.Is(err, ErrNotFound) {
		return Availability{}, ErrNotFound
	} else if err != nil {
		return Availability{}, errors.Join(ErrRoomReplicaUnavailable, err)
	}
	overlap, err := s.repo.HasActiveOverlap(ctx, args.RoomID, checkIn, checkOut)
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

func (s *Service) Cancel(ctx context.Context, id uuid.UUID) (Booking, error) {
	if err := s.ensureOwner(ctx, id); err != nil {
		return Booking{}, err
	}
	booking, err := s.repo.Cancel(ctx, id, s.clock())
	if err != nil {
		return Booking{}, err
	}
	correlation.Logger(ctx).InfoContext(ctx, "booking canceled", "booking_id", booking.ID.String(), "room_id", booking.RoomID.String())
	return booking, nil
}

func (s *Service) Complete(ctx context.Context, id uuid.UUID) (Booking, error) {
	if err := s.ensureOwner(ctx, id); err != nil {
		return Booking{}, err
	}
	booking, err := s.repo.Complete(ctx, id)
	if err != nil {
		return Booking{}, err
	}
	correlation.Logger(ctx).InfoContext(ctx, "booking completed", "booking_id", booking.ID.String(), "room_id", booking.RoomID.String())
	return booking, nil
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.ensureOwner(ctx, id); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
}

func (s *Service) ensureOwner(ctx context.Context, id uuid.UUID) error {
	ownerSubject, err := callerSubject(ctx)
	if err != nil {
		return err
	}
	booking, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if booking.OwnerSubject != ownerSubject {
		return ErrForbidden
	}
	return nil
}

func callerSubject(ctx context.Context) (string, error) {
	principal, ok := gatewayauth.PrincipalFromContext(ctx)
	if !ok || principal.Subject == "" {
		return "", ErrUnauthenticated
	}
	return principal.Subject, nil
}

func (s *Service) OnGuestsValidated(ctx context.Context, messageID uuid.UUID, ev contract.GuestsValidated) error {
	return s.advance(ctx, messageID, contract.EventGuestsValidated, ev.BookingID, "guests validated", func(sg Saga, b Booking) (SagaStep, bool, error) {
		return decideGuestsValidated(sg, b, ev)
	})
}

func (s *Service) OnGuestValidationFailed(ctx context.Context, messageID uuid.UUID, ev contract.GuestValidationFailed) error {
	return s.advance(ctx, messageID, contract.EventGuestValidationFailed, ev.BookingID, "guest validation failed", func(sg Saga, b Booking) (SagaStep, bool, error) {
		return decideGuestValidationFailed(sg, b, ev)
	})
}

func (s *Service) OnRoomReserved(ctx context.Context, messageID uuid.UUID, ev contract.RoomReserved) error {
	return s.advance(ctx, messageID, contract.EventRoomReserved, ev.BookingID, "room reserved", func(sg Saga, b Booking) (SagaStep, bool, error) {
		return decideRoomReserved(sg, b, ev)
	})
}

func (s *Service) OnRoomReservationFailed(ctx context.Context, messageID uuid.UUID, ev contract.RoomReservationFailed) error {
	return s.advance(ctx, messageID, contract.EventRoomReservationFailed, ev.BookingID, "room reservation failed", func(sg Saga, b Booking) (SagaStep, bool, error) {
		return decideRoomReservationFailed(sg, b, ev)
	})
}

func (s *Service) OnRoomReleased(ctx context.Context, messageID uuid.UUID, ev contract.RoomReleased) error {
	return s.advance(ctx, messageID, contract.EventRoomReleased, ev.BookingID, "room released", func(sg Saga, b Booking) (SagaStep, bool, error) {
		return decideRoomReleased(sg, b, ev)
	})
}

func (s *Service) OnNotificationSent(ctx context.Context, messageID uuid.UUID, ev contract.NotificationSent) error {
	return s.advance(ctx, messageID, contract.EventNotificationSent, ev.BookingID, "notification sent", func(sg Saga, b Booking) (SagaStep, bool, error) {
		return decideNotificationSent(sg, b, ev)
	})
}

func (s *Service) advance(ctx context.Context, messageID uuid.UUID, messageType, bookingIDText, what string, decide func(Saga, Booking) (SagaStep, bool, error)) error {
	bookingID, err := uuid.Parse(bookingIDText)
	if err != nil {
		return err
	}
	result, err := s.sagas.Advance(ctx, messageID, messageType, bookingID, decide)
	if err != nil {
		correlation.Logger(ctx).ErrorContext(ctx, "saga advance failed", "step", what, "booking_id", bookingIDText, "error", err)
		return err
	}
	s.recordSagaAdvance(ctx, result)
	correlation.Logger(ctx).InfoContext(ctx, "saga advanced", "step", what, "booking_id", bookingIDText)
	return nil
}

func (s *Service) recordSagaAdvance(ctx context.Context, result SagaAdvanceResult) {
	if !result.Advanced {
		return
	}
	if step := sagaStepLabel(result.PreviousState, result.NextState); step != "" {
		s.metrics.RecordSagaStep(ctx, step, result.AdvancedAt.Sub(result.StepStartedAt))
	}
	for _, cmd := range result.Step.Outbox {
		if cmd.EventType == contract.EventReleaseRoom {
			s.metrics.AddSagaCompensation(ctx, "release_room")
		}
	}
	if outcome := sagaOutcome(result.NextState); outcome != "" {
		s.metrics.AddSagaCompleted(ctx, outcome, result.AdvancedAt.Sub(result.StartedAt))
	}
}

func sagaStepLabel(from, to SagaState) string {
	switch {
	case from == SagaValidatingGuests:
		return "validate_guests"
	case from == SagaReservingRoom:
		return "reserve_room"
	case from == SagaCompensating && to == SagaCancelled:
		return "release_room"
	case from == SagaSendingNotification:
		return "notification"
	default:
		return ""
	}
}

func sagaOutcome(state SagaState) string {
	switch state {
	case SagaCompleted:
		return "completed"
	case SagaCancelled:
		return "compensated"
	case SagaCompletedWithNotificationFailure:
		return "failed"
	default:
		return ""
	}
}

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}
