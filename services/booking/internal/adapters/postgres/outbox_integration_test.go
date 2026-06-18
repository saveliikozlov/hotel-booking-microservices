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
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"
)

type fakeOutboxPublisher struct {
	mu       sync.Mutex
	failIDs  map[uuid.UUID]bool
	contexts map[uuid.UUID]context.Context
}

func (f *fakeOutboxPublisher) Publish(ctx context.Context, msg app.OutboxMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.contexts == nil {
		f.contexts = map[uuid.UUID]context.Context{}
	}
	f.contexts[msg.ID] = ctx
	if f.failIDs[msg.ID] {
		return errors.New("simulated publish failure")
	}
	return nil
}

func (f *fakeOutboxPublisher) contextFor(id uuid.UUID) context.Context {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.contexts[id]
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

func insertOutboxWithTrace(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, createdAt time.Time, traceparent, correlationID string) {
	t.Helper()
	_, err := pool.Exec(ctx, `
		insert into outbox (id, event_type, payload, created_at, traceparent, correlation_id)
		values ($1, $2, $3::jsonb, $4, $5, $6)`,
		id, contract.EventType, []byte(`{"bookingId":"x"}`), createdAt, traceparent, correlationID)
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

func TestCountPendingCountsOnlyUnpublished(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	insertOutbox(t, ctx, pool, uuid.New(), time.Now().Add(-2*time.Minute))
	insertOutbox(t, ctx, pool, uuid.New(), time.Now().Add(-1*time.Minute))
	publishedID := uuid.New()
	insertOutbox(t, ctx, pool, publishedID, time.Now().Add(-3*time.Minute))
	if _, err := pool.Exec(ctx, `update outbox set status = 'published', published_at = now() where id = $1`, publishedID); err != nil {
		t.Fatalf("mark published: %v", err)
	}

	n, err := repo.CountPending(ctx)
	if err != nil {
		t.Fatalf("CountPending: %v", err)
	}
	if n != 2 {
		t.Fatalf("CountPending = %d, want 2", n)
	}
}

func outboxStatus(t *testing.T, ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) string {
	t.Helper()
	var status string
	if err := pool.QueryRow(ctx, `select status from outbox where id=$1`, id).Scan(&status); err != nil {
		t.Fatalf("query outbox status %s: %v", id, err)
	}
	return status
}

// A row that exhausts its publish retries must be parked as 'dead': it leaves
// the pending set, is surfaced by CountDead, and is never re-attempted — so a
// poison message can no longer linger forever as unpublished or be retried in
// an infinite loop.
func TestPublishPendingParksDeadAfterMaxRetries(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	id := uuid.New()
	insertOutbox(t, ctx, pool, id, time.Now().Add(-time.Minute))
	// Pre-age to one attempt below the cap so a single failure trips 'dead'.
	if _, err := pool.Exec(ctx, `update outbox set retry_count = 9 where id = $1`, id); err != nil {
		t.Fatalf("seed retry_count: %v", err)
	}

	pub := &fakeOutboxPublisher{failIDs: map[uuid.UUID]bool{id: true}}
	if _, failed, err := repo.PublishPending(ctx, pub, 10); err != nil || failed != 1 {
		t.Fatalf("PublishPending: failed=%d err=%v, want 1/nil", failed, err)
	}

	if got := outboxStatus(t, ctx, pool, id); got != "dead" {
		t.Fatalf("status = %q, want dead", got)
	}
	if n, err := repo.CountPending(ctx); err != nil || n != 0 {
		t.Fatalf("CountPending = %d err=%v, want 0/nil", n, err)
	}
	if n, err := repo.CountDead(ctx); err != nil || n != 1 {
		t.Fatalf("CountDead = %d err=%v, want 1/nil", n, err)
	}

	// A dead row must not be re-attempted on the next cycle.
	if published, _, err := repo.PublishPending(ctx, &fakeOutboxPublisher{}, 10); err != nil || published != 0 {
		t.Fatalf("dead row re-attempted: published=%d err=%v, want 0/nil", published, err)
	}
}

func TestPublishPendingRestoresTraceAndCorrelationContext(t *testing.T) {
	ctx := context.Background()
	pool := postgresPool(t, ctx)
	repo := postgres.NewRepository(pool)

	id := uuid.New()
	traceparent := "00-01020304050607080910111213141516-2122232425262728-01"
	correlationID := "corr-outbox-trace"
	insertOutboxWithTrace(t, ctx, pool, id, time.Now().Add(-time.Minute), traceparent, correlationID)

	pub := &fakeOutboxPublisher{}
	published, failed, err := repo.PublishPending(ctx, pub, 10)
	if err != nil {
		t.Fatalf("PublishPending: %v", err)
	}
	if published != 1 || failed != 0 {
		t.Fatalf("published=%d failed=%d, want 1/0", published, failed)
	}

	publishCtx := pub.contextFor(id)
	if publishCtx == nil {
		t.Fatal("publisher did not capture context")
	}
	if got := correlation.IDFromContext(publishCtx); got != correlationID {
		t.Fatalf("correlation id = %q, want %q", got, correlationID)
	}
	wantTraceID := trace.TraceID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16}
	if got := trace.SpanContextFromContext(publishCtx).TraceID(); got != wantTraceID {
		t.Fatalf("trace id = %s, want %s", got, wantTraceID)
	}
}
