package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) DeliverConfirmation(ctx context.Context, event contract.BookingConfirmed) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	now := time.Now().UTC().Truncate(time.Microsecond)
	if _, err := tx.Exec(ctx, `insert into notifications (id,booking_id,status,delivered_at,created_at) values ($1,$2,'Sent',$3,$3)`, uuid.New(), event.BookingID, now); err != nil {
		return err
	}
	payload, err := json.Marshal(contract.NotificationSent{BookingID: event.BookingID})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into outbox (id,event_type,exchange,routing_key,payload,created_at,traceparent,correlation_id) values ($1,$2,$3,$4,$5::jsonb,$6,$7,$8)`, uuid.New(), contract.EventNotificationSent, contract.SagaExchange, contract.EventNotificationSent, payload, now, traceparentFromContext(ctx), nullableString(correlation.IDFromContext(ctx))); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) PublishPending(ctx context.Context, publisher app.OutboxPublisher, batchSize int) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `select id,event_type,exchange,routing_key,payload,traceparent,correlation_id from outbox where published_at is null and retry_count < 10 order by created_at,id limit $1 for update skip locked`, batchSize)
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
		if _, err := tx.Exec(ctx, `update outbox set published_at=$2 where id=$1`, message.ID, time.Now().UTC()); err != nil {
			return err
		}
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
