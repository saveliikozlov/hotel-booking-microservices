package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"

	"github.com/jackc/pgx/v5"
	"go.opentelemetry.io/otel/propagation"
)

func (r *Repository) PublishPending(ctx context.Context, pub app.OutboxPublisher, batchSize int) (published, failed int, err error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer func() {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			correlation.Logger(ctx).WarnContext(ctx, "rollback publish pending transaction", "error", rollbackErr)
		}
	}()

	rows, err := tx.Query(ctx, `
		select id, event_type, payload, traceparent, correlation_id
		from outbox
		where published_at is null
		  and retry_count < 10
		order by created_at, id
		limit $1
		for update skip locked`, batchSize)
	if err != nil {
		return 0, 0, err
	}

	var batch []app.OutboxMessage
	for rows.Next() {
		var m app.OutboxMessage
		if scanErr := rows.Scan(&m.ID, &m.EventType, &m.Payload, &m.Traceparent, &m.CorrelationID); scanErr != nil {
			rows.Close()
			return 0, 0, scanErr
		}
		batch = append(batch, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	now := time.Now().UTC()
	for _, m := range batch {
		publishCtx := publishingContext(ctx, m)
		if publishErr := pub.Publish(publishCtx, m); publishErr != nil {
			correlation.Logger(publishCtx).ErrorContext(publishCtx, "publish outbox message",
				"outbox_id", m.ID,
				"event_type", m.EventType,
				"error", publishErr,
			)
			if _, execErr := tx.Exec(ctx, `update outbox set retry_count = retry_count + 1 where id = $1`, m.ID); execErr != nil {
				return published, failed, execErr
			}
			failed++
			continue
		}
		if _, execErr := tx.Exec(ctx, `update outbox set published_at = $2 where id = $1`, m.ID, now); execErr != nil {
			return published, failed, execErr
		}
		correlation.Logger(publishCtx).InfoContext(publishCtx, "outbox message published",
			"outbox_id", m.ID,
			"event_type", m.EventType,
		)
		published++
	}

	if err := tx.Commit(ctx); err != nil {
		return published, failed, err
	}
	return published, failed, nil
}

func (r *Repository) CountPending(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.QueryRow(ctx, `select count(*) from outbox where published_at is null`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func publishingContext(ctx context.Context, msg app.OutboxMessage) context.Context {
	if msg.CorrelationID != nil {
		ctx = correlation.WithID(ctx, *msg.CorrelationID)
	}
	if msg.Traceparent == nil {
		return ctx
	}
	return propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{
		contract.HeaderTraceparent: *msg.Traceparent,
	})
}
