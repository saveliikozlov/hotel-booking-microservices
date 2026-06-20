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

// outboxMaxRetries is the attempt count after which a row is parked as 'dead'
// instead of retried forever, so a poison message can neither linger as
// unpublished nor loop indefinitely. Dead rows are logged for visibility.
const outboxMaxRetries = 10

// CountPending counts drainable outbox rows (status 'pending'), matching the
// PublishPending work query so the backlog gauge can reach zero.
func (r *Repository) CountPending(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.QueryRow(ctx, `select count(*) from outbox where status = 'pending'`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// CountDead counts rows parked after exhausting publish retries. Non-zero means
// messages were stranded and need operator attention.
func (r *Repository) CountDead(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.QueryRow(ctx, `select count(*) from outbox where status = 'dead'`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (r *Repository) PublishPending(ctx context.Context, publisher app.OutboxPublisher, batchSize int) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		select id, event_type, exchange, routing_key, payload, traceparent, correlation_id
		from outbox where status = 'pending'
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
			var newStatus string
			if scanErr := tx.QueryRow(ctx, `
				update outbox
				set retry_count = retry_count + 1,
				    status = case when retry_count + 1 >= $2 then 'dead' else status end
				where id = $1
				returning status`, message.ID, outboxMaxRetries).Scan(&newStatus); scanErr != nil {
				return errors.Join(err, scanErr)
			}
			if newStatus == "dead" {
				correlation.Logger(publishCtx).ErrorContext(publishCtx, "outbox message dead-lettered after exhausting retries",
					"outbox_id", message.ID, "event_type", message.EventType, "max_retries", outboxMaxRetries)
			}
			continue
		}
		if _, err := tx.Exec(ctx, `update outbox set status='published', published_at=$2 where id=$1`, message.ID, now); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
