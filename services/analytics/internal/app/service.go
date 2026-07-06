package app

import "context"

type Querier interface {
	HotelsByCity(ctx context.Context) ([]HotelsByCity, error)
	HotelCapacity(ctx context.Context) ([]HotelCapacity, error)
	RoomPriceSummary(ctx context.Context) ([]RoomPriceSummary, error)
	GuestsSummary(ctx context.Context) (GuestsSummary, error)
	GuestBookingSummary(ctx context.Context, guestID string) (GuestBookingSummary, error)
}

type Service struct {
	queries Querier
}

func NewService(queries Querier) *Service {
	return &Service{queries: queries}
}

func (s *Service) HotelsByCity(ctx context.Context) ([]HotelsByCity, error) {
	return s.queries.HotelsByCity(ctx)
}

func (s *Service) HotelCapacity(ctx context.Context) ([]HotelCapacity, error) {
	return s.queries.HotelCapacity(ctx)
}

func (s *Service) RoomPriceSummary(ctx context.Context) ([]RoomPriceSummary, error) {
	return s.queries.RoomPriceSummary(ctx)
}

func (s *Service) GuestsSummary(ctx context.Context) (GuestsSummary, error) {
	return s.queries.GuestsSummary(ctx)
}

func (s *Service) GuestBookingSummary(ctx context.Context, guestID string) (GuestBookingSummary, error) {
	return s.queries.GuestBookingSummary(ctx, guestID)
}
