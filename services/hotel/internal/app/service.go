package app

import (
	"context"
	"errors"
	"log/slog"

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
		slog.WarnContext(ctx, "hotel creation rejected", "reason", "invalid", "error", err)
		return Hotel{}, err
	}
	created, err := s.store.CreateHotel(ctx, hotel)
	if err != nil {
		return Hotel{}, err
	}
	slog.InfoContext(ctx, "hotel created", "hotel_id", created.ID, "name", created.Name, "city", created.City)
	return created, nil
}

func (s *Service) UpdateHotel(ctx context.Context, id uuid.UUID, args UpdateHotelArgs) (Hotel, error) {
	hotel, err := NewHotel(id, args.Name, args.Address, args.City, args.StarRating, args.Description)
	if err != nil {
		slog.WarnContext(ctx, "hotel update rejected", "reason", "invalid", "hotel_id", id, "error", err)
		return Hotel{}, err
	}
	updated, err := s.store.UpdateHotel(ctx, hotel)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			slog.WarnContext(ctx, "hotel update rejected", "reason", "not_found", "hotel_id", id)
		}
		return Hotel{}, err
	}
	slog.InfoContext(ctx, "hotel updated", "hotel_id", updated.ID)
	return updated, nil
}

func (s *Service) DeleteHotel(ctx context.Context, id uuid.UUID) error {
	if err := s.store.DeleteHotel(ctx, id); err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			slog.WarnContext(ctx, "hotel delete rejected", "reason", "not_found", "hotel_id", id)
		case errors.Is(err, ErrReferenced):
			slog.WarnContext(ctx, "hotel delete rejected", "reason", "referenced", "hotel_id", id)
		}
		return err
	}
	slog.InfoContext(ctx, "hotel deleted", "hotel_id", id)
	return nil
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
		slog.WarnContext(ctx, "room creation rejected", "reason", "invalid", "hotel_id", args.HotelID, "error", err)
		return Room{}, err
	}
	created, err := s.store.CreateRoom(ctx, room)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			slog.WarnContext(ctx, "room creation rejected", "reason", "hotel_not_found", "hotel_id", args.HotelID)
		case errors.Is(err, ErrDuplicate):
			slog.WarnContext(ctx, "room creation rejected", "reason", "duplicate", "hotel_id", args.HotelID, "room_number", args.RoomNumber)
		}
		return Room{}, err
	}
	s.metrics.RoomCreated(ctx, created.Type, created.PricePerNightCents)
	slog.InfoContext(ctx, "room created", "room_id", created.ID, "hotel_id", created.HotelID, "type", created.Type, "price_cents", created.PricePerNightCents)
	return created, nil
}

func (s *Service) UpdateRoom(ctx context.Context, id uuid.UUID, args UpdateRoomArgs) (Room, error) {
	existing, err := s.store.GetRoom(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			slog.WarnContext(ctx, "room update rejected", "reason", "not_found", "room_id", id)
		}
		return Room{}, err
	}
	room, err := NewRoom(id, existing.HotelID, args.RoomNumber, args.Type, args.PricePerNightCents, args.MaxGuests)
	if err != nil {
		slog.WarnContext(ctx, "room update rejected", "reason", "invalid", "room_id", id, "error", err)
		return Room{}, err
	}
	updated, err := s.store.UpdateRoom(ctx, room)
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			slog.WarnContext(ctx, "room update rejected", "reason", "duplicate", "room_id", id, "room_number", args.RoomNumber)
		}
		return Room{}, err
	}
	slog.InfoContext(ctx, "room updated", "room_id", updated.ID)
	return updated, nil
}

func (s *Service) DeleteRoom(ctx context.Context, id uuid.UUID) error {
	if err := s.store.DeleteRoom(ctx, id); err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			slog.WarnContext(ctx, "room delete rejected", "reason", "not_found", "room_id", id)
		case errors.Is(err, ErrReferenced):
			slog.WarnContext(ctx, "room delete rejected", "reason", "referenced_by_booking", "room_id", id)
		}
		return err
	}
	slog.InfoContext(ctx, "room deleted", "room_id", id)
	return nil
}

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}
