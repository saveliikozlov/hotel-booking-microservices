//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/postgres"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeOutboxPublisher struct {
	mu      sync.Mutex
	failIDs map[uuid.UUID]bool
}

func (f *fakeOutboxPublisher) Publish(_ context.Context, msg app.OutboxMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failIDs[msg.ID] {
		return errors.New("simulated publish failure")
	}
	return nil
}

func insertOutbox(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, createdAt time.Time) {
	t.Helper()
	_, err := pool.Exec(ctx, `
		insert into outbox (id, event_type, payload, created_at)
		values ($1, $2, $3::jsonb, $4)`,
		id, contract.EventType, []byte(`{"bookingId":"x"}`), createdAt)
	if err != nil {
		t.Fatalf("insert outbox %s: %v", id, err)
	}
}

func outboxState(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (publishedAt *time.Time, retryCount int) {
	t.Helper()
	if err := pool.QueryRow(ctx, `select published_at, retry_count from outbox where id=$1`, id).
		Scan(&publishedAt, &retryCount); err != nil {
		t.Fatalf("query outbox %s: %v", id, err)
	}
	return publishedAt, retryCount
}

func TestPublishPendingMarksPublishedAndBumpsRetryOnFailure(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	okID := uuid.New()
	failID := uuid.New()
	insertOutbox(t, ctx, pool, okID, time.Now().Add(-2*time.Minute))
	insertOutbox(t, ctx, pool, failID, time.Now().Add(-1*time.Minute))

	pub := &fakeOutboxPublisher{failIDs: map[uuid.UUID]bool{failID: true}}
	published, failed, err := repo.PublishPending(ctx, pub, 10)
	if err != nil {
		t.Fatalf("PublishPending: %v", err)
	}
	if published != 1 || failed != 1 {
		t.Fatalf("published=%d failed=%d, want 1/1", published, failed)
	}

	if pubAt, retry := outboxState(t, ctx, pool, okID); pubAt == nil || retry != 0 {
		t.Errorf("ok row: published_at=%v retry=%d, want set/0", pubAt, retry)
	}
	if pubAt, retry := outboxState(t, ctx, pool, failID); pubAt != nil || retry != 1 {
		t.Errorf("fail row: published_at=%v retry=%d, want nil/1", pubAt, retry)
	}
}

func TestPublishPendingHonorsBatchSize(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	base := time.Now().Add(-5 * time.Minute)
	for i := 0; i < 3; i++ {
		insertOutbox(t, ctx, pool, uuid.New(), base.Add(time.Duration(i)*time.Second))
	}

	pub := &fakeOutboxPublisher{}
	published, failed, err := repo.PublishPending(ctx, pub, 2)
	if err != nil {
		t.Fatalf("PublishPending: %v", err)
	}
	if published != 2 || failed != 0 {
		t.Fatalf("published=%d failed=%d, want 2/0", published, failed)
	}

	var remaining int
	if err := pool.QueryRow(ctx, `select count(*) from outbox where published_at is null`).Scan(&remaining); err != nil {
		t.Fatalf("count unpublished: %v", err)
	}
	if remaining != 1 {
		t.Fatalf("unpublished rows = %d, want 1", remaining)
	}
}
