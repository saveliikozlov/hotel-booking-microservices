package app

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

type Service struct {
	guests    GuestClient
	analytics AnalyticsClient
}

func NewService(guests GuestClient, analytics AnalyticsClient) *Service {
	return &Service{guests: guests, analytics: analytics}
}

func (s *Service) Evaluate(ctx context.Context, guestID uuid.UUID) (Evaluation, error) {
	type guestResult struct {
		profile GuestProfile
		err     error
	}
	type analyticsResult struct {
		summary GuestBookingSummary
		err     error
	}
	guestCh := make(chan guestResult, 1)
	analyticsCh := make(chan analyticsResult, 1)

	go func() {
		profile, err := s.guests.GetGuest(ctx, guestID)
		guestCh <- guestResult{profile: profile, err: err}
	}()
	go func() {
		summary, err := s.analytics.GuestBookingSummary(ctx, guestID)
		analyticsCh <- analyticsResult{summary: summary, err: err}
	}()

	var profile GuestProfile
	var summary GuestBookingSummary
	for range 2 {
		select {
		case result := <-guestCh:
			if result.err != nil {
				return failClosed(guestID), errors.Join(ErrSignalUnavailable, result.err)
			}
			profile = result.profile
		case result := <-analyticsCh:
			if result.err != nil {
				return failClosed(guestID), errors.Join(ErrSignalUnavailable, result.err)
			}
			summary = result.summary
		case <-ctx.Done():
			return failClosed(guestID), errors.Join(ErrSignalUnavailable, ctx.Err())
		}
	}
	if profile.ID == uuid.Nil {
		profile.ID = guestID
	}
	return score(profile, summary), nil
}

func failClosed(guestID uuid.UUID) Evaluation {
	return Evaluation{
		GuestID:  guestID,
		Score:    40,
		Decision: DecisionPrepaymentRequired,
		Reasons:  []string{"signal_unavailable"},
	}
}
