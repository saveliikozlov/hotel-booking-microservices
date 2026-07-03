package postgres

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) CreatePendingSaga(ctx context.Context, ownerSubject string, roomID uuid.UUID, checkIn, checkOut time.Time, totalPriceCents int, guestIDs []uuid.UUID, forceConfirmationFailure bool, now time.Time) (app.Booking, error) {
	now = now.Truncate(time.Microsecond)
	correlationID := correlation.IDFromContext(ctx)

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return app.Booking{}, err
	}
	defer func() {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			correlation.Logger(ctx).WarnContext(ctx, "rollback create pending saga transaction", "error", rollbackErr)
		}
	}()

	bookingID := uuid.New()
	if _, err = tx.Exec(ctx, `
		insert into bookings (id, owner_subject, room_id, check_in_date, check_out_date, status, total_price_cents, created_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8)`,
		bookingID, ownerSubject, roomID, checkIn, checkOut, app.StatusPending, totalPriceCents, now); err != nil {
		return app.Booking{}, err
	}

	guestIDsCopy := make([]uuid.UUID, len(guestIDs))
	for i, guestID := range guestIDs {
		if _, err = tx.Exec(ctx, `insert into booking_guests (id, booking_id, guest_id) values ($1,$2,$3)`, uuid.New(), bookingID, guestID); err != nil {
			return app.Booking{}, err
		}
		guestIDsCopy[i] = guestID
	}

	if _, err = tx.Exec(ctx, `
		insert into booking_sagas (id, booking_id, correlation_id, state, force_confirmation_failure, version, created_at, updated_at)
		values ($1,$2,$3,$4,$5,0,$6,$6)`,
		uuid.New(), bookingID, correlationID, string(app.SagaValidatingGuests), forceConfirmationFailure, now); err != nil {
		return app.Booking{}, err
	}

	guestTexts := make([]string, len(guestIDsCopy))
	for i, g := range guestIDsCopy {
		guestTexts[i] = g.String()
	}
	if err = insertOutboxTx(ctx, tx, app.OutboxCommand{
		EventType:  contractEventValidateGuests,
		Exchange:   sagaExchange,
		RoutingKey: contractEventValidateGuests,
		Payload:    mustValidateGuestsPayload(bookingID, guestTexts),
	}, now); err != nil {
		return app.Booking{}, err
	}

	if err = tx.Commit(ctx); err != nil {
		return app.Booking{}, err
	}

	stored := app.StoredBooking{
		ID:              bookingID,
		OwnerSubject:    ownerSubject,
		RoomID:          roomID,
		CheckInDate:     checkIn,
		CheckOutDate:    checkOut,
		Status:          app.StatusPending,
		TotalPriceCents: totalPriceCents,
		CreatedAt:       now,
		GuestIDs:        guestIDsCopy,
	}
	return stored.Public(), nil
}

func (r *Repository) Advance(ctx context.Context, messageID uuid.UUID, messageType string, bookingID uuid.UUID, decide func(app.Saga, app.Booking) (app.SagaStep, bool, error)) (app.SagaAdvanceResult, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return app.SagaAdvanceResult{}, err
	}
	defer func() {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			correlation.Logger(ctx).WarnContext(ctx, "rollback saga advance transaction", "error", rollbackErr)
		}
	}()

	claimed, err := claimMessageProcessing(ctx, tx, messageID, messageType)
	if err != nil {
		return app.SagaAdvanceResult{}, err
	}
	if !claimed {
		slog.InfoContext(ctx, "duplicate saga message skipped", "message_id", messageID.String(), "event_type", messageType)
		return app.SagaAdvanceResult{Duplicate: true}, nil
	}

	saga, err := scanSagaRow(tx.QueryRow(ctx, `
		select booking_id, correlation_id, state, reservation_id, force_confirmation_failure, failure_reason, version, created_at, updated_at
		from booking_sagas where booking_id=$1 for update`, bookingID))
	if errors.Is(err, pgx.ErrNoRows) {
		return app.SagaAdvanceResult{}, app.ErrNotFound
	}
	if err != nil {
		return app.SagaAdvanceResult{}, err
	}

	booking, err := r.loadBookingTx(ctx, tx, bookingID)
	if err != nil {
		return app.SagaAdvanceResult{}, err
	}

	step, ok, err := decide(saga, booking)
	if err != nil {
		return app.SagaAdvanceResult{}, err
	}
	if !ok {
		if err := tx.Commit(ctx); err != nil {
			return app.SagaAdvanceResult{}, err
		}
		return app.SagaAdvanceResult{PreviousState: saga.State, NextState: saga.State, StartedAt: saga.CreatedAt, StepStartedAt: saga.UpdatedAt}, nil
	}

	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err = tx.Exec(ctx, `
		update booking_sagas
		set state=$2,
			reservation_id=coalesce($3, reservation_id),
			failure_reason=coalesce($4, failure_reason),
			version=version+1,
			updated_at=$5
		where booking_id=$1`, bookingID, string(step.NextState), step.ReservationID, step.FailureReason, now); err != nil {
		return app.SagaAdvanceResult{}, err
	}
	if step.BookingStatus != nil {
		if _, err = tx.Exec(ctx, `update bookings set status=$2 where id=$1`, bookingID, string(*step.BookingStatus)); err != nil {
			return app.SagaAdvanceResult{}, err
		}
	}
	for _, cmd := range step.Outbox {
		if err = insertOutboxTx(ctx, tx, cmd, now); err != nil {
			return app.SagaAdvanceResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return app.SagaAdvanceResult{}, err
	}
	return app.SagaAdvanceResult{
		Advanced:      true,
		PreviousState: saga.State,
		NextState:     step.NextState,
		Step:          step,
		StartedAt:     saga.CreatedAt,
		StepStartedAt: saga.UpdatedAt,
		AdvancedAt:    now,
	}, nil
}

func (r *Repository) loadBookingTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (app.Booking, error) {
	var b app.StoredBooking
	if err := scanBooking(tx.QueryRow(ctx, `select id, owner_subject, room_id, check_in_date, check_out_date, status, total_price_cents, created_at from bookings where id=$1`, id), &b); err != nil {
		return app.Booking{}, err
	}
	rows, err := tx.Query(ctx, `select guest_id from booking_guests where booking_id=$1 order by guest_id`, id)
	if err != nil {
		return app.Booking{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var g uuid.UUID
		if err := rows.Scan(&g); err != nil {
			return app.Booking{}, err
		}
		b.GuestIDs = append(b.GuestIDs, g)
	}
	if err := rows.Err(); err != nil {
		return app.Booking{}, err
	}
	return b.Public(), nil
}

func (r *Repository) GetWithSaga(ctx context.Context, id uuid.UUID) (app.Booking, *app.SagaView, error) {
	booking, err := r.Get(ctx, id)
	if err != nil {
		return app.Booking{}, nil, err
	}
	view, err := scanSagaView(r.db.QueryRow(ctx, `select state, correlation_id, failure_reason from booking_sagas where booking_id=$1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return booking, nil, nil
	}
	if err != nil {
		return app.Booking{}, nil, err
	}
	return booking, view, nil
}

func (r *Repository) CountActiveSagas(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRow(ctx, `
		select count(*)
		from booking_sagas
		where state not in ('Completed', 'Cancelled', 'CompletedWithNotificationFailure')`).Scan(&n)
	return n, err
}

func scanSagaRow(row pgx.Row) (app.Saga, error) {
	var s app.Saga
	var state string
	if err := row.Scan(&s.BookingID, &s.CorrelationID, &state, &s.ReservationID, &s.ForceConfirmationFailure, &s.FailureReason, &s.Version, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return app.Saga{}, err
	}
	s.State = app.SagaState(state)
	return s, nil
}

func scanSagaView(row pgx.Row) (*app.SagaView, error) {
	var v app.SagaView
	var state string
	if err := row.Scan(&state, &v.CorrelationID, &v.FailureReason); err != nil {
		return nil, err
	}
	v.State = app.SagaState(state)
	return &v, nil
}
