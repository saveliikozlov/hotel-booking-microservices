package app

import (
	"context"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/pagination"

	"github.com/google/uuid"
)

type Store interface {
	List(ctx context.Context, page pagination.Page) ([]Guest, error)
	Get(ctx context.Context, id uuid.UUID) (Guest, error)
	GetByEmail(ctx context.Context, email string) (Guest, error)
	ExistingIDs(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)
	Create(ctx context.Context, guest Guest) (Guest, error)
	Update(ctx context.Context, guest Guest) (Guest, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) List(ctx context.Context, page pagination.Page) ([]Guest, error) {
	return s.store.List(ctx, page)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Guest, error) {
	return s.store.Get(ctx, id)
}

func (s *Service) GetByEmail(ctx context.Context, email string) (Guest, error) {
	return s.store.GetByEmail(ctx, email)
}

// ExistingIDs returns the subset of ids that exist in the store.
func (s *Service) ExistingIDs(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	return s.store.ExistingIDs(ctx, ids)
}

func (s *Service) Create(ctx context.Context, args CreateGuestArgs) (Guest, error) {
	guest, err := NewGuest(uuid.Nil, args.FirstName, args.LastName, args.Email, args.Phone)
	if err != nil {
		return Guest{}, err
	}
	return s.store.Create(ctx, guest)
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, args UpdateGuestArgs) (Guest, error) {
	guest, err := NewGuest(id, args.FirstName, args.LastName, args.Email, args.Phone)
	if err != nil {
		return Guest{}, err
	}
	return s.store.Update(ctx, guest)
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	return s.store.Delete(ctx, id)
}

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}
