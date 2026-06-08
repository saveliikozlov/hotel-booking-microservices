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

	done := outbox.StartPublisher(ctx, store, fakePublisher{}, 5*time.Millisecond, 10)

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
