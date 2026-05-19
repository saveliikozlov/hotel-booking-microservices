package postgres

import (
	"context"
	"log/slog"
	"time"
)

// StartPendingCleanup starts a background goroutine that expires pending
// bookings on the given interval. It returns a done channel that is closed
// when the goroutine exits — callers may block on it after cancelling ctx.
func StartPendingCleanup(ctx context.Context, repo *Repository, interval time.Duration) <-chan struct{} {
	done := make(chan struct{})
	ticker := time.NewTicker(interval)
	go func() {
		defer close(done)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				count, err := repo.ExpirePending(ctx, now.UTC())
				if err != nil {
					slog.Error("expire pending bookings", "error", err)
					continue
				}
				if count > 0 {
					slog.Info("expired pending bookings", "count", count)
				}
			}
		}
	}()
	return done
}
