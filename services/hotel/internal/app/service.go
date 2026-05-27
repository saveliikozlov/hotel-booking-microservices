package app

import (
	"context"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/app/metrics"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/google/uuid"
)

type Store interface {
	ListHotels(ctx context.Context, page pagination.Page, includeRooms bool) ([]Hotel, error)
	GetHotel(ctx context.Context, id uuid.UUID, includeRooms bool) (Hotel, error)
	CreateHotel(ctx context.Context, hotel Hotel) (Hotel, error)
	UpdateHotel(ctx context.Context, hotel Hotel) (Hotel, error)
	DeleteHotel(ctx context.Context, id uuid.UUID) error
	ListRooms(ctx context.Context, hotelID *uuid.UUID, page pagination.Page) ([]Room, error)
	GetRoom(ctx context.Context, id uuid.UUID) (Room, error)
	CreateRoom(ctx context.Context, room Room) (Room, error)
	UpdateRoom(ctx context.Context, room Room) (Room, error)
	DeleteRoom(ctx context.Context, id uuid.UUID) error
}

type Service struct {
	store   Store
	metrics metrics.Metrics
}

func NewService(store Store, m metrics.Metrics) *Service {
	if m == nil {
		m = metrics.NoOp{}
	}
	return &Service{store: store, metrics: m}
}

func (s *Service) ListHotels(ctx context.Context, page pagination.Page, includeRooms bool) ([]Hotel, error) {
	return s.store.ListHotels(ctx, page, includeRooms)
}

func (s *Service) GetHotel(ctx context.Context, id uuid.UUID, includeRooms bool) (Hotel, error) {
	return s.store.GetHotel(ctx, id, includeRooms)
}

func (s *Service) CreateHotel(ctx context.Context, args CreateHotelArgs) (Hotel, error) {
	hotel, err := NewHotel(uuid.Nil, args.Name, args.Address, args.City, args.StarRating, args.Description)
	if err != nil {
		return Hotel{}, err
	}
	return s.store.CreateHotel(ctx, hotel)
}

func (s *Service) UpdateHotel(ctx context.Context, id uuid.UUID, args UpdateHotelArgs) (Hotel, error) {
	hotel, err := NewHotel(id, args.Name, args.Address, args.City, args.StarRating, args.Description)
	if err != nil {
		return Hotel{}, err
	}
	return s.store.UpdateHotel(ctx, hotel)
}

func (s *Service) DeleteHotel(ctx context.Context, id uuid.UUID) error {
	return s.store.DeleteHotel(ctx, id)
}

func (s *Service) ListRooms(ctx context.Context, hotelID *uuid.UUID, page pagination.Page) ([]Room, error) {
	return s.store.ListRooms(ctx, hotelID, page)
}

func (s *Service) GetRoom(ctx context.Context, id uuid.UUID) (Room, error) {
	return s.store.GetRoom(ctx, id)
}

func (s *Service) CreateRoom(ctx context.Context, args CreateRoomArgs) (Room, error) {
	room, err := NewRoom(uuid.Nil, args.HotelID, args.RoomNumber, args.Type, args.PricePerNightCents, args.MaxGuests)
	if err != nil {
		return Room{}, err
	}
	created, err := s.store.CreateRoom(ctx, room)
	if err != nil {
		return Room{}, err
	}
	s.metrics.RoomCreated(ctx, created.Type, created.PricePerNightCents)
	return created, nil
}

func (s *Service) UpdateRoom(ctx context.Context, id uuid.UUID, args UpdateRoomArgs) (Room, error) {
	existing, err := s.store.GetRoom(ctx, id)
	if err != nil {
		return Room{}, err
	}
	room, err := NewRoom(id, existing.HotelID, args.RoomNumber, args.Type, args.PricePerNightCents, args.MaxGuests)
	if err != nil {
		return Room{}, err
	}
	return s.store.UpdateRoom(ctx, room)
}

func (s *Service) DeleteRoom(ctx context.Context, id uuid.UUID) error {
	return s.store.DeleteRoom(ctx, id)
}

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}
