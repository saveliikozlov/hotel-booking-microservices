package postgres

import (
	"context"
	"log/slog"
	"time"
)

func StartPendingCleanup(ctx context.Context, repo *Repository, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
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
}
