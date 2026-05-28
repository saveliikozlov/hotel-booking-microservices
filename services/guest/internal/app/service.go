package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app/metrics"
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
	store   Store
	metrics metrics.Metrics
}

func NewService(store Store, m metrics.Metrics) *Service {
	if m == nil {
		m = metrics.NoOp{}
	}
	return &Service{store: store, metrics: m}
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

func (s *Service) ExistingIDs(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	s.metrics.IDCheckBatch(ctx, len(ids))
	return s.store.ExistingIDs(ctx, ids)
}

func (s *Service) Create(ctx context.Context, args CreateGuestArgs) (Guest, error) {
	guest, err := NewGuest(uuid.Nil, args.FirstName, args.LastName, args.Email, args.Phone)
	if err != nil {
		s.metrics.GuestRegistered(ctx, metrics.ResultInvalid)
		slog.WarnContext(ctx, "guest registration rejected", "reason", "invalid", "email", args.Email, "error", err)
		return Guest{}, err
	}
	created, err := s.store.Create(ctx, guest)
	if err != nil {
		if errors.Is(err, ErrDuplicate) {
			s.metrics.GuestRegistered(ctx, metrics.ResultDuplicate)
			slog.WarnContext(ctx, "guest registration rejected", "reason", "duplicate", "email", args.Email)
		}
		return Guest{}, err
	}
	s.metrics.GuestRegistered(ctx, metrics.ResultOK)
	slog.InfoContext(ctx, "guest registered", "guest_id", created.ID, "email", created.Email)
	return created, nil
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, args UpdateGuestArgs) (Guest, error) {
	guest, err := NewGuest(id, args.FirstName, args.LastName, args.Email, args.Phone)
	if err != nil {
		slog.WarnContext(ctx, "guest update rejected", "reason", "invalid", "guest_id", id, "error", err)
		return Guest{}, err
	}
	updated, err := s.store.Update(ctx, guest)
	if err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			slog.WarnContext(ctx, "guest update rejected", "reason", "not_found", "guest_id", id)
		case errors.Is(err, ErrDuplicate):
			slog.WarnContext(ctx, "guest update rejected", "reason", "duplicate", "guest_id", id, "email", args.Email)
		}
		return Guest{}, err
	}
	slog.InfoContext(ctx, "guest updated", "guest_id", updated.ID)
	return updated, nil
}

func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.store.Delete(ctx, id); err != nil {
		switch {
		case errors.Is(err, ErrNotFound):
			slog.WarnContext(ctx, "guest delete rejected", "reason", "not_found", "guest_id", id)
		case errors.Is(err, ErrReferenced):
			slog.WarnContext(ctx, "guest delete rejected", "reason", "referenced_by_booking", "guest_id", id)
		}
		return err
	}
	slog.InfoContext(ctx, "guest deleted", "guest_id", id)
	return nil
}

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}
