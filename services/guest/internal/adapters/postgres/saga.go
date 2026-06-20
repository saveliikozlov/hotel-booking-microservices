package postgres

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func (r *Repository) ValidateGuests(ctx context.Context, command app.ValidateGuestsCommand) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	claimed, err := claimMessageProcessing(ctx, tx, command.MessageID, contract.EventValidateGuests)
	if err != nil {
		return err
	}
	if !claimed {
		slog.InfoContext(ctx, "duplicate saga message skipped", "message_id", command.MessageID.String(), "event_type", contract.EventValidateGuests)
		return nil
	}

	rows, err := tx.Query(ctx, `select id from guests where id = any($1)`, command.GuestIDs)
	if err != nil {
		return err
	}
	found := make(map[uuid.UUID]struct{}, len(command.GuestIDs))
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		found[id] = struct{}{}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	missing := make([]string, 0)
	for _, id := range command.GuestIDs {
		if _, ok := found[id]; !ok {
			missing = append(missing, id.String())
		}
	}

	eventType := contract.EventGuestsValidated
	payload, err := json.Marshal(contract.GuestsValidated{BookingID: command.BookingID.String(), GuestCount: len(command.GuestIDs)})
	if len(missing) > 0 {
		eventType = contract.EventGuestValidationFailed
		payload, err = json.Marshal(contract.GuestValidationFailed{BookingID: command.BookingID.String(), MissingGuestIDs: missing})
	}
	if err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := tx.Exec(ctx, `
		insert into outbox (id, event_type, exchange, routing_key, payload, created_at, traceparent, correlation_id)
		values ($1,$2,$3,$4,$5::jsonb,$6,$7,$8)`,
		uuid.New(), eventType, contract.SagaExchange, eventType, payload, now,
		traceparentFromContext(ctx), nullableString(correlation.IDFromContext(ctx))); err != nil {
		return err
	}
	return tx.Commit(ctx)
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
