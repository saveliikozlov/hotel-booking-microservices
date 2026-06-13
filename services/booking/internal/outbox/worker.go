package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
)

// Store drains unpublished outbox rows. Implemented by postgres.Repository.
type Store interface {
	PublishPending(ctx context.Context, pub app.OutboxPublisher, batchSize int) (published, failed int, err error)
}

type Recorder interface {
	AddPublished(ctx context.Context, n int64)
	AddFailed(ctx context.Context, n int64)
}

// StartPublisher starts a background goroutine that drains the outbox to the
// broker on the given interval. It mirrors StartPendingCleanup: it returns a
// done channel closed when the goroutine exits after ctx is cancelled.
func StartPublisher(ctx context.Context, store Store, publisher app.OutboxPublisher, recorder Recorder, interval time.Duration, batchSize int) <-chan struct{} {
	done := make(chan struct{})
	ticker := time.NewTicker(interval)
	go func() {
		defer close(done)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				published, failed, err := store.PublishPending(ctx, publisher, batchSize)
				if err != nil {
					slog.Error("publish pending outbox", "error", err)
					continue
				}
				if published > 0 {
					recorder.AddPublished(ctx, int64(published))
				}
				if failed > 0 {
					recorder.AddFailed(ctx, int64(failed))
				}
				if published > 0 || failed > 0 {
					slog.Info("outbox publish cycle", "published", published, "failed", failed)
				}
			}
		}
	}()
	return done
}
