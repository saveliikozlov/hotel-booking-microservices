package rabbitmq

import (
	"context"
	"errors"
	"io"
	"testing"
)

type closerFunc func() error

func (f closerFunc) Close() error { return f() }

func TestReadinessCheckerOpensAndClosesChannel(t *testing.T) {
	opened := false
	closed := false
	checker := &readinessChecker{
		isClosed: func() bool { return false },
		openChannel: func() (io.Closer, error) {
			opened = true
			return closerFunc(func() error {
				closed = true
				return nil
			}), nil
		},
	}

	if err := checker.Check(context.Background()); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !opened || !closed {
		t.Fatalf("channel opened/closed = %t/%t, want true/true", opened, closed)
	}
}

func TestReadinessCheckerRejectsClosedConnection(t *testing.T) {
	checker := &readinessChecker{
		isClosed: func() bool { return true },
		openChannel: func() (io.Closer, error) {
			t.Fatal("closed connection must not open channel")
			return nil, nil
		},
	}

	if err := checker.Check(context.Background()); err == nil {
		t.Fatal("Check returned nil for closed connection")
	}
}

func TestReadinessCheckerReportsChannelFailure(t *testing.T) {
	wantErr := errors.New("broker unavailable")
	checker := &readinessChecker{
		isClosed: func() bool { return false },
		openChannel: func() (io.Closer, error) {
			return nil, wantErr
		},
	}

	if err := checker.Check(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("Check error = %v, want wrapped %v", err, wantErr)
	}
}

func TestReadinessCheckerHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	checker := &readinessChecker{
		isClosed: func() bool {
			t.Fatal("canceled check must not inspect connection")
			return false
		},
	}

	if err := checker.Check(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Check error = %v, want context canceled", err)
	}
}
