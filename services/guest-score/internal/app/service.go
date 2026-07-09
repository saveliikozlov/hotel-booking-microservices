package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

type Service struct {
	guests GuestClient
	rooms  RoomClient
	clock  func() time.Time
}

func NewService(guests GuestClient, rooms RoomClient, clock func() time.Time) *Service {
	if clock == nil {
		clock = time.Now
	}
	return &Service{guests: guests, rooms: rooms, clock: clock}
}

func (s *Service) Evaluate(ctx context.Context, req EvaluationRequest) (Evaluation, error) {
	type guestResult struct {
		profile GuestProfile
		err     error
	}
	type roomResult struct {
		room RoomProfile
		err  error
	}
	guestCh := make(chan guestResult, 1)
	roomCh := make(chan roomResult, 1)

	go func() {
		profile, err := s.guests.GetGuest(ctx, req.GuestID)
		guestCh <- guestResult{profile: profile, err: err}
	}()
	go func() {
		room, err := s.rooms.GetRoom(ctx, req.RoomID)
		roomCh <- roomResult{room: room, err: err}
	}()

	var profile GuestProfile
	var room RoomProfile
	for range 2 {
		select {
		case result := <-guestCh:
			if errors.Is(result.err, ErrGuestNotFound) {
				return Evaluation{GuestID: req.GuestID, RoomID: req.RoomID, Score: 0, Decision: DecisionDeclined, Reasons: []string{"guest_not_found"}}, nil
			}
			if result.err != nil {
				return Evaluation{}, errors.Join(ErrSignalUnavailable, result.err)
			}
			profile = result.profile
		case result := <-roomCh:
			if errors.Is(result.err, ErrRoomNotFound) {
				return Evaluation{GuestID: req.GuestID, RoomID: req.RoomID, Score: 0, Decision: DecisionDeclined, Reasons: []string{"room_not_found"}}, nil
			}
			if result.err != nil {
				return Evaluation{}, errors.Join(ErrSignalUnavailable, result.err)
			}
			room = result.room
		case <-ctx.Done():
			return Evaluation{}, errors.Join(ErrSignalUnavailable, ctx.Err())
		}
	}
	if profile.ID == uuid.Nil {
		profile.ID = req.GuestID
	}
	if room.ID == uuid.Nil {
		room.ID = req.RoomID
	}
	return score(s.clock(), profile, room, req), nil
}
