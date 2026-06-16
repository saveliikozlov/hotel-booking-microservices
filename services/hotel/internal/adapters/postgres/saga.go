package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/hotel/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func (r *Repository) ReserveRoom(ctx context.Context, command app.ReserveRoomCommand) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	claimed, err := claimMessageProcessing(ctx, tx, command.MessageID, contract.EventReserveRoom)
	if err != nil {
		return err
	}
	if !claimed {
		slog.InfoContext(ctx, "duplicate saga message skipped", "message_id", command.MessageID.String(), "event_type", contract.EventReserveRoom)
		return nil
	}

	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1::text, 0))`, command.RoomID); err != nil {
		return err
	}

	var maxGuests int
	err = tx.QueryRow(ctx, `select max_guests from rooms where id=$1`, command.RoomID).Scan(&maxGuests)
	if errors.Is(err, pgx.ErrNoRows) {
		return finishReservationFailure(ctx, tx, command.MessageID, command.BookingID, "RoomNotFound", "room does not exist")
	}
	if err != nil {
		return err
	}
	if command.GuestCount > maxGuests {
		return finishReservationFailure(ctx, tx, command.MessageID, command.BookingID, "CapacityExceeded", "guest count exceeds room capacity")
	}

	var overlaps bool
	if err := tx.QueryRow(ctx, `
		select exists (
			select 1 from room_reservations
			where room_id=$1 and status='Reserved'
			  and check_in_date < $3 and check_out_date > $2
		)`, command.RoomID, command.CheckIn, command.CheckOut).Scan(&overlaps); err != nil {
		return err
	}
	if overlaps {
		return finishReservationFailure(ctx, tx, command.MessageID, command.BookingID, "DatesUnavailable", "room is already reserved for the requested dates")
	}

	reservationID := uuid.New()
	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := tx.Exec(ctx, `
		insert into room_reservations (id, booking_id, room_id, check_in_date, check_out_date, status, created_at)
		values ($1,$2,$3,$4,$5,'Reserved',$6)`, reservationID, command.BookingID, command.RoomID, command.CheckIn, command.CheckOut, now); err != nil {
		return err
	}
	payload, err := json.Marshal(contract.RoomReserved{BookingID: command.BookingID.String(), ReservationID: reservationID.String()})
	if err != nil {
		return err
	}
	if err := insertSagaOutbox(ctx, tx, contract.EventRoomReserved, payload, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) ReleaseRoom(ctx context.Context, command app.ReleaseRoomCommand) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	claimed, err := claimMessageProcessing(ctx, tx, command.MessageID, contract.EventReleaseRoom)
	if err != nil {
		return err
	}
	if !claimed {
		slog.InfoContext(ctx, "duplicate saga message skipped", "message_id", command.MessageID.String(), "event_type", contract.EventReleaseRoom)
		return nil
	}

	var status string
	err = tx.QueryRow(ctx, `
		select status
		from room_reservations
		where booking_id=$1 and id=$2
		for update`, command.BookingID, command.ReservationID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("no reservation %s for booking %s", command.ReservationID, command.BookingID)
	}
	if err != nil {
		return err
	}
	if status == "Reserved" {
		if _, err := tx.Exec(ctx, `update room_reservations set status='Released' where booking_id=$1 and id=$2`, command.BookingID, command.ReservationID); err != nil {
			return err
		}
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	payload, err := json.Marshal(contract.RoomReleased{BookingID: command.BookingID.String(), ReservationID: command.ReservationID.String()})
	if err != nil {
		return err
	}
	if err := insertSagaOutbox(ctx, tx, contract.EventRoomReleased, payload, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func finishReservationFailure(ctx context.Context, tx pgx.Tx, messageID, bookingID uuid.UUID, code, message string) error {
	now := time.Now().UTC().Truncate(time.Microsecond)
	payload, err := json.Marshal(contract.RoomReservationFailed{BookingID: bookingID.String(), Code: code, Message: message})
	if err != nil {
		return err
	}
	if err := insertSagaOutbox(ctx, tx, contract.EventRoomReservationFailed, payload, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertSagaOutbox(ctx context.Context, tx pgx.Tx, eventType string, payload []byte, now time.Time) error {
	_, err := tx.Exec(ctx, `
		insert into outbox (id,event_type,exchange,routing_key,payload,created_at,traceparent,correlation_id)
		values ($1,$2,$3,$4,$5::jsonb,$6,$7,$8)`, uuid.New(), eventType, contract.SagaExchange, eventType, payload, now,
		traceparentFromContext(ctx), nullableString(correlation.IDFromContext(ctx)))
	return err
}

func traceparentFromContext(ctx context.Context) *string {
	if !trace.SpanContextFromContext(ctx).IsValid() {
		return nil
	}
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	return nullableString(carrier.Get(contract.HeaderTraceparent))
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
