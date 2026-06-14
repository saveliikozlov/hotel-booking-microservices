package outbox

import (
	"context"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/app"
	"log/slog"
	"time"
)

type Store interface {
	PublishPending(context.Context, app.OutboxPublisher, int) error
}

func StartPublisher(ctx context.Context, store Store, publisher app.OutboxPublisher, interval time.Duration, batchSize int) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := store.PublishPending(ctx, publisher, batchSize); err != nil {
					slog.ErrorContext(ctx, "publish notification outbox", "error", err)
				}
			}
		}
	}()
	return done
}
