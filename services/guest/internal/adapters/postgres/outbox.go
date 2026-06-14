package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/guest/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"go.opentelemetry.io/otel/propagation"
)

func (r *Repository) PublishPending(ctx context.Context, publisher app.OutboxPublisher, batchSize int) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		select id, event_type, exchange, routing_key, payload, traceparent, correlation_id
		from outbox where published_at is null and retry_count < 10
		order by created_at, id limit $1 for update skip locked`, batchSize)
	if err != nil {
		return err
	}
	var messages []app.OutboxMessage
	for rows.Next() {
		var message app.OutboxMessage
		if err := rows.Scan(&message.ID, &message.EventType, &message.Exchange, &message.RoutingKey, &message.Payload, &message.Traceparent, &message.CorrelationID); err != nil {
			rows.Close()
			return err
		}
		messages = append(messages, message)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	now := time.Now().UTC()
	for _, message := range messages {
		publishCtx := ctx
		if message.CorrelationID != nil {
			publishCtx = correlation.WithID(publishCtx, *message.CorrelationID)
		}
		if message.Traceparent != nil {
			publishCtx = propagation.TraceContext{}.Extract(publishCtx, propagation.MapCarrier{contract.HeaderTraceparent: *message.Traceparent})
		}
		if err := publisher.Publish(publishCtx, message); err != nil {
			if _, updateErr := tx.Exec(ctx, `update outbox set retry_count=retry_count+1 where id=$1`, message.ID); updateErr != nil {
				return errors.Join(err, updateErr)
			}
			continue
		}
		if _, err := tx.Exec(ctx, `update outbox set published_at=$2 where id=$1`, message.ID, now); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
