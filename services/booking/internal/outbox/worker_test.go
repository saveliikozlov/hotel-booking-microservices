package outbox_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/outbox"
)

type fakePublisher struct{}

func (fakePublisher) Publish(context.Context, app.OutboxMessage) error { return nil }

type fakeStore struct {
	mu     sync.Mutex
	calls  int
	called chan struct{}
}

func (f *fakeStore) PublishPending(_ context.Context, _ app.OutboxPublisher, _ int) (int, int, error) {
	f.mu.Lock()
	f.calls++
	first := f.calls == 1
	f.mu.Unlock()
	if first {
		close(f.called)
	}
	return 0, 0, nil
}

func TestStartPublisherCallsStoreAndStopsOnCancel(t *testing.T) {
	store := &fakeStore{called: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())

	done := outbox.StartPublisher(ctx, store, fakePublisher{}, &fakeRecorder{recorded: make(chan struct{}, 1)}, 5*time.Millisecond, 10)

	select {
	case <-store.called:
	case <-time.After(2 * time.Second):
		t.Fatal("PublishPending was not called within 2s")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop after ctx cancel")
	}
}

type fakeRecorder struct {
	mu        sync.Mutex
	published int64
	failed    int64
	recorded  chan struct{}
}

func (f *fakeRecorder) AddPublished(_ context.Context, n int64) {
	f.mu.Lock()
	f.published += n
	f.mu.Unlock()
	select {
	case f.recorded <- struct{}{}:
	default:
	}
}

func (f *fakeRecorder) AddFailed(_ context.Context, n int64) {
	f.mu.Lock()
	f.failed += n
	f.mu.Unlock()
}

type oneShotStore struct {
	mu    sync.Mutex
	calls int
}

func (s *oneShotStore) PublishPending(_ context.Context, _ app.OutboxPublisher, _ int) (int, int, error) {
	s.mu.Lock()
	s.calls++
	first := s.calls == 1
	s.mu.Unlock()
	if first {
		return 2, 1, nil
	}
	return 0, 0, nil
}

func TestStartPublisherRecordsPublishedAndFailed(t *testing.T) {
	recorder := &fakeRecorder{recorded: make(chan struct{}, 1)}
	ctx, cancel := context.WithCancel(context.Background())

	done := outbox.StartPublisher(ctx, &oneShotStore{}, fakePublisher{}, recorder, 5*time.Millisecond, 10)

	select {
	case <-recorder.recorded:
	case <-time.After(2 * time.Second):
		t.Fatal("recorder was not called within 2s")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop after cancel")
	}

	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if recorder.published != 2 {
		t.Errorf("published = %d, want 2", recorder.published)
	}
	if recorder.failed != 1 {
		t.Errorf("failed = %d, want 1", recorder.failed)
	}
}
