package app

import (
	"context"
	"errors"
	"testing"
	"time"

	gatewayauth "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/auth"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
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
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, nil, fixedClock, m)

	_, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     guestIDs,
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if !errors.Is(err, ErrGuestCapacityExceeded) {
		t.Fatalf("error = %v, want ErrGuestCapacityExceeded", err)
	}
}

func TestServiceCreatePersistsPendingBooking(t *testing.T) {
	roomID := uuid.New()
	guestID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 2}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, nil, fixedClock, m)

	created, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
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

func TestServiceCreatePersistsOwnerFromPrincipal(t *testing.T) {
	roomID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 1}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, nil, fixedClock, m)

	_, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{uuid.New()},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if repo.createdOwnerSubject != "alice-sub" {
		t.Fatalf("created owner = %q, want alice-sub", repo.createdOwnerSubject)
	}
}

func TestServiceCreateEvaluatesGuestScoreBeforeSaga(t *testing.T) {
	roomID := uuid.New()
	guestID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 2}}
	evaluator := &fakeGuestScoreEvaluator{evaluation: GuestScoreEvaluation{GuestID: guestID, Score: 80, Decision: "approved"}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, evaluator, fixedClock, m)

	_, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{guestID},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if evaluator.guestID != guestID {
		t.Fatalf("evaluated guest = %s, want %s", evaluator.guestID, guestID)
	}
	if evaluator.roomID != roomID || evaluator.guestCount != 1 || evaluator.nights != 2 {
		t.Fatalf("evaluation args room=%s guests=%d nights=%d", evaluator.roomID, evaluator.guestCount, evaluator.nights)
	}
	if len(repo.createdGuestIDs) != 1 {
		t.Fatal("booking saga was not created after approved score")
	}
}

func TestServiceCreateStopsWhenGuestScoreRequiresPrepayment(t *testing.T) {
	roomID := uuid.New()
	guestID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 2}}
	evaluator := &fakeGuestScoreEvaluator{evaluation: GuestScoreEvaluation{GuestID: guestID, Score: 40, Decision: "prepayment_required"}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, evaluator, fixedClock, m)

	_, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{guestID},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if !errors.Is(err, ErrPrepaymentRequired) {
		t.Fatalf("error = %v, want ErrPrepaymentRequired", err)
	}
	if len(repo.createdGuestIDs) != 0 {
		t.Fatal("booking saga should not be created when prepayment is required")
	}
}

func TestServiceCreateStopsWhenGuestScoreDeclines(t *testing.T) {
	roomID := uuid.New()
	guestID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 2}}
	evaluator := &fakeGuestScoreEvaluator{evaluation: GuestScoreEvaluation{GuestID: guestID, Score: 35, Decision: "declined"}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, evaluator, fixedClock, m)

	_, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{guestID},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if !errors.Is(err, ErrGuestScoreDeclined) {
		t.Fatalf("error = %v, want ErrGuestScoreDeclined", err)
	}
	if len(repo.createdGuestIDs) != 0 {
		t.Fatal("booking saga should not be created when guest score declines")
	}
}

func TestServiceCreateReturnsUnavailableWhenGuestScoreFails(t *testing.T) {
	roomID := uuid.New()
	guestID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 2}}
	evaluator := &fakeGuestScoreEvaluator{err: errors.New("guest score unavailable")}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, evaluator, fixedClock, m)

	_, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{guestID},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if !errors.Is(err, ErrGuestScoreUnavailable) {
		t.Fatalf("error = %v, want ErrGuestScoreUnavailable", err)
	}
	if len(repo.createdGuestIDs) != 0 {
		t.Fatal("booking saga should not be created when guest score is unavailable")
	}
}

func TestServiceListFiltersByCaller(t *testing.T) {
	repo := &fakeBookingCreator{}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, fakeHotelClient{}, nil, fixedClock, m)

	_, err := svc.List(principalContext("alice-sub"), pagination.Page{Limit: 10})

	if err != nil {
		t.Fatalf("List error = %v", err)
	}
	if repo.listOwnerSubject != "alice-sub" {
		t.Fatalf("list owner = %q, want alice-sub", repo.listOwnerSubject)
	}
}

func TestServiceGetViewRejectsOtherOwner(t *testing.T) {
	bookingID := uuid.New()
	repo := &fakeBookingCreator{getBooking: Booking{ID: bookingID, OwnerSubject: "bob-sub"}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, fakeHotelClient{}, nil, fixedClock, m)

	_, _, err := svc.GetView(principalContext("alice-sub"), bookingID)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("error = %v, want ErrForbidden", err)
	}
}

func TestServiceCancelRejectsOtherOwner(t *testing.T) {
	bookingID := uuid.New()
	repo := &fakeBookingCreator{getBooking: Booking{ID: bookingID, OwnerSubject: "bob-sub"}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, fakeHotelClient{}, nil, fixedClock, m)

	_, err := svc.Cancel(principalContext("alice-sub"), bookingID)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("error = %v, want ErrForbidden", err)
	}
	if repo.cancelCalled {
		t.Fatal("Cancel should not update another owner's booking")
	}
}

func TestServiceAvailabilityReturnsNotFoundForUnknownRoom(t *testing.T) {
	roomID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{err: ErrNotFound}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, nil, fixedClock, m)

	_, err := svc.Availability(context.Background(), CheckAvailabilityArgs{
		RoomID:       roomID,
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestServiceCreateReportsRoomReplicaFailure(t *testing.T) {
	roomID := uuid.New()
	repo := &fakeBookingCreator{}
	roomReader := fakeHotelClient{err: errors.New("database unavailable")}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, roomReader, nil, fixedClock, m)

	_, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{uuid.New()},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})

	if !errors.Is(err, ErrRoomReplicaUnavailable) {
		t.Fatalf("error = %v, want ErrRoomReplicaUnavailable", err)
	}
}

func TestServiceAvailabilityReturnsUnavailableForOverlap(t *testing.T) {
	roomID := uuid.New()
	repo := &fakeBookingCreator{overlap: true}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 2}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, nil, fixedClock, m)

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

func TestCreateStartsSagaWithoutGuestSyncRead(t *testing.T) {
	roomID := uuid.New()
	guestID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 2}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, nil, fixedClock, m)

	created, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{guestID},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if created.Status != StatusPending {
		t.Fatalf("status = %v, want Pending", created.Status)
	}
	if created.TotalPriceCents != 20000 {
		t.Fatalf("total = %d, want 20000 (10000/night * 2 nights)", created.TotalPriceCents)
	}
}

func TestCreateRejectsOverCapacity(t *testing.T) {
	roomID := uuid.New()
	repo := &fakeBookingCreator{}
	hotel := fakeHotelClient{room: RoomDetails{ID: roomID, PricePerNightCents: 10000, MaxGuests: 1}}
	m, _ := NewMetrics()
	svc := NewService(repo, &fakeSagaRepo{}, hotel, nil, fixedClock, m)

	_, err := svc.Create(principalContext("alice-sub"), CreateBookingArgs{
		RoomID:       roomID,
		GuestIDs:     []uuid.UUID{uuid.New(), uuid.New()},
		CheckInDate:  "2099-06-01",
		CheckOutDate: "2099-06-03",
	})
	if !errors.Is(err, ErrGuestCapacityExceeded) {
		t.Fatalf("error = %v, want ErrGuestCapacityExceeded", err)
	}
}

func TestOnGuestsValidatedDelegatesToAdvance(t *testing.T) {
	bookingID := uuid.New()
	sr := &fakeSagaRepo{
		saga:    Saga{State: SagaValidatingGuests, BookingID: bookingID},
		booking: sampleBooking(),
	}
	sr.booking.ID = bookingID
	m, _ := NewMetrics()
	svc := NewService(&fakeBookingCreator{}, sr, fakeHotelClient{}, nil, fixedClock, m)

	messageID := uuid.New()
	err := svc.OnGuestsValidated(context.Background(), messageID, contract.GuestsValidated{
		BookingID:  bookingID.String(),
		GuestCount: 1,
	})
	if err != nil {
		t.Fatalf("OnGuestsValidated error = %v", err)
	}
	if sr.advancedID != bookingID {
		t.Fatalf("advanced bookingID = %v, want %v", sr.advancedID, bookingID)
	}
	if sr.messageID != messageID || sr.messageType != contract.EventGuestsValidated {
		t.Fatalf("message = %s/%s, want %s/%s", sr.messageID, sr.messageType, messageID, contract.EventGuestsValidated)
	}
	if sr.lastStep.NextState != SagaReservingRoom {
		t.Fatalf("next state = %v, want ReservingRoom", sr.lastStep.NextState)
	}
}

func TestOnGuestValidationFailedDelegatesToCancellation(t *testing.T) {
	bookingID := uuid.New()
	sr := &fakeSagaRepo{
		saga:    Saga{State: SagaValidatingGuests, BookingID: bookingID},
		booking: sampleBooking(),
	}
	sr.booking.ID = bookingID
	m, _ := NewMetrics()
	svc := NewService(&fakeBookingCreator{}, sr, fakeHotelClient{}, nil, fixedClock, m)

	err := svc.OnGuestValidationFailed(context.Background(), uuid.New(), contract.GuestValidationFailed{
		BookingID:       bookingID.String(),
		MissingGuestIDs: []string{uuid.NewString()},
	})
	if err != nil {
		t.Fatalf("OnGuestValidationFailed error = %v", err)
	}
	if sr.lastStep.NextState != SagaCancelled {
		t.Fatalf("next state = %v, want Cancelled", sr.lastStep.NextState)
	}
}

func TestOnRoomReservationFailedDelegatesToCancellation(t *testing.T) {
	bookingID := uuid.New()
	sr := &fakeSagaRepo{
		saga:    Saga{State: SagaReservingRoom, BookingID: bookingID},
		booking: sampleBooking(),
	}
	sr.booking.ID = bookingID
	m, _ := NewMetrics()
	svc := NewService(&fakeBookingCreator{}, sr, fakeHotelClient{}, nil, fixedClock, m)

	err := svc.OnRoomReservationFailed(context.Background(), uuid.New(), contract.RoomReservationFailed{
		BookingID: bookingID.String(),
		Code:      "room_unavailable",
		Message:   "room already reserved",
	})
	if err != nil {
		t.Fatalf("OnRoomReservationFailed error = %v", err)
	}
	if sr.lastStep.NextState != SagaCancelled {
		t.Fatalf("next state = %v, want Cancelled", sr.lastStep.NextState)
	}
}

type fakeBookingCreator struct {
	overlap             bool
	createdGuestIDs     []uuid.UUID
	createdOwnerSubject string
	listOwnerSubject    string
	getBooking          Booking
	cancelCalled        bool
}

func (f *fakeBookingCreator) List(context.Context, pagination.Page) ([]Booking, error) {
	return nil, nil
}

func (f *fakeBookingCreator) ListByOwner(_ context.Context, ownerSubject string, _ pagination.Page) ([]Booking, error) {
	f.listOwnerSubject = ownerSubject
	return []Booking{{ID: uuid.New(), OwnerSubject: ownerSubject}}, nil
}

func (f *fakeBookingCreator) Get(context.Context, uuid.UUID) (Booking, error) {
	return f.getBooking, nil
}

func (f *fakeBookingCreator) GetWithSaga(context.Context, uuid.UUID) (Booking, *SagaView, error) {
	return f.getBooking, nil, nil
}

func (f *fakeBookingCreator) HasActiveOverlap(context.Context, uuid.UUID, time.Time, time.Time) (bool, error) {
	return f.overlap, nil
}

func (f *fakeBookingCreator) CreatePendingSaga(_ context.Context, ownerSubject string, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, _ bool, _ time.Time) (Booking, error) {
	f.createdGuestIDs = guestIDs
	f.createdOwnerSubject = ownerSubject
	return Booking{
		ID:              uuid.New(),
		OwnerSubject:    ownerSubject,
		RoomID:          roomID,
		CheckInDate:     daterange.Format(checkIn),
		CheckOutDate:    daterange.Format(checkOut),
		Status:          StatusPending,
		TotalPriceCents: totalPriceCents,
		GuestIDs:        guestIDs,
	}, nil
}

func (f *fakeBookingCreator) Cancel(context.Context, uuid.UUID, time.Time) (Booking, error) {
	f.cancelCalled = true
	return Booking{}, nil
}

func (f *fakeBookingCreator) Complete(context.Context, uuid.UUID) (Booking, error) {
	return Booking{}, nil
}

func (f *fakeBookingCreator) Delete(context.Context, uuid.UUID) error {
	return nil
}

type fakeSagaRepo struct {
	saga        Saga
	booking     Booking
	messageID   uuid.UUID
	messageType string
	advancedID  uuid.UUID
	lastStep    SagaStep
}

func (f *fakeSagaRepo) Advance(_ context.Context, messageID uuid.UUID, messageType string, bookingID uuid.UUID, decide func(Saga, Booking) (SagaStep, bool, error)) (SagaAdvanceResult, error) {
	f.messageID = messageID
	f.messageType = messageType
	f.advancedID = bookingID
	step, _, err := decide(f.saga, f.booking)
	if err != nil {
		return SagaAdvanceResult{Advanced: false, PreviousState: f.saga.State, NextState: f.saga.State}, err
	}
	f.lastStep = step
	return SagaAdvanceResult{Advanced: true, PreviousState: f.saga.State, NextState: step.NextState, Step: step}, nil
}

type fakeHotelClient struct {
	room RoomDetails
	err  error
}

func (f fakeHotelClient) GetRoom(context.Context, uuid.UUID) (RoomDetails, error) {
	return f.room, f.err
}

type fakeGuestScoreEvaluator struct {
	evaluation GuestScoreEvaluation
	guestID    uuid.UUID
	roomID     uuid.UUID
	guestCount int
	nights     int
	err        error
}

func (f *fakeGuestScoreEvaluator) Evaluate(_ context.Context, guestID, roomID uuid.UUID, guestCount, nights int) (GuestScoreEvaluation, error) {
	f.guestID = guestID
	f.roomID = roomID
	f.guestCount = guestCount
	f.nights = nights
	return f.evaluation, f.err
}

func principalContext(subject string) context.Context {
	return gatewayauth.WithPrincipal(context.Background(), gatewayauth.Principal{Subject: subject, Roles: []string{"customer"}})
}
