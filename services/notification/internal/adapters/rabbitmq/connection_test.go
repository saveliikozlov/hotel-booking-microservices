package rabbitmq

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type fakeAMQPConnection struct{ closed atomic.Bool }

func (c *fakeAMQPConnection) Channel() (*amqp.Channel, error)                  { return nil, errors.New("unused") }
func (c *fakeAMQPConnection) IsClosed() bool                                   { return c.closed.Load() }
func (c *fakeAMQPConnection) NotifyClose(ch chan *amqp.Error) chan *amqp.Error { return ch }
func (c *fakeAMQPConnection) Close() error                                     { c.closed.Store(true); return nil }

func TestConnectionReadinessIsNonBlockingState(t *testing.T) {
	c := NewConnection("amqp://guest:guest@127.0.0.1:1/?connection_timeout=50", nil)
	if err := c.Check(context.Background()); err == nil {
		t.Fatal("new connection reported ready before a channel succeeded")
	}
	c.ready.Store(true)
	if err := c.Check(context.Background()); err != nil {
		t.Fatalf("ready connection check: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Check(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled check = %v, want context.Canceled", err)
	}
}

func TestConnectionCloseClearsReadinessAndPreventsRedial(t *testing.T) {
	c := NewConnection("amqp://guest:guest@127.0.0.1:1/?connection_timeout=50", nil)
	c.ready.Store(true)
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := c.Check(context.Background()); err == nil {
		t.Fatal("closed connection reported ready")
	}
	if _, err := c.Channel(); !errors.Is(err, amqp.ErrClosed) {
		t.Fatalf("Channel after Close = %v, want amqp.ErrClosed", err)
	}
}

func TestConnectionSatisfiesInterfaces(t *testing.T) {
	var _ channelProvider = (*Connection)(nil)
	var _ channelProvider = (*amqp.Connection)(nil)
}

func TestStaleConnectionCannotClearRecoveredReadiness(t *testing.T) {
	current := &amqp.Connection{}
	stale := &amqp.Connection{}
	c := NewConnection("unused", nil)
	c.conn = current
	c.ready.Store(true)

	c.markNotReady(stale)
	if err := c.Check(context.Background()); err != nil {
		t.Fatalf("stale connection cleared readiness: %v", err)
	}
	c.markNotReady(current)
	if err := c.Check(context.Background()); err == nil {
		t.Fatal("current connection failure did not clear readiness")
	}
}

func TestCloseDuringDialCannotInstallConnection(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	dialed := &fakeAMQPConnection{}
	c := NewConnection("unused", nil)
	c.dial = func(string, time.Duration) (amqpConnection, error) {
		close(started)
		<-release
		return dialed, nil
	}

	errCh := make(chan error, 1)
	go func() {
		_, err := c.ensure()
		errCh <- err
	}()
	<-started
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	close(release)
	if err := <-errCh; !errors.Is(err, amqp.ErrClosed) {
		t.Fatalf("ensure after concurrent Close = %v, want amqp.ErrClosed", err)
	}
	if !dialed.IsClosed() {
		t.Fatal("connection completed after shutdown was not closed")
	}
	if err := c.Check(context.Background()); err == nil {
		t.Fatal("connection became ready after shutdown")
	}
}

func TestConnectionUsesBoundedDialTimeout(t *testing.T) {
	c := NewConnection("unused", nil)
	var got time.Duration
	c.dial = func(_ string, timeout time.Duration) (amqpConnection, error) {
		got = timeout
		return nil, errors.New("stop after capturing timeout")
	}
	_, _ = c.ensure()
	if got != connectionTimeout {
		t.Fatalf("dial timeout = %s, want %s", got, connectionTimeout)
	}
}
