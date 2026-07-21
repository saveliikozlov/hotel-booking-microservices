package resilience

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/failsafe-go/failsafe-go/circuitbreaker"
)

func TestDavidCircuitBreakerOpensAndRejectsNextCall(t *testing.T) {
	const minimumThroughput uint32 = 5

	settings := DefaultSettings()
	settings.MaxRetries = 0
	settings.CircuitBreakerFailureRate = 1
	settings.CircuitBreakerMinThroughput = uint(minimumThroughput)
	settings.CircuitBreakerSamplingPeriod = time.Minute
	settings.CircuitBreakerOpenDuration = time.Minute

	pipeline := New("failing-dependency", settings)
	var invocations atomic.Uint32
	failingOperation := func(context.Context) ([]byte, error) {
		invocations.Add(1)
		return nil, fmt.Errorf("dependency unavailable: %w", ErrTransient)
	}

	for attempt := uint32(1); attempt <= minimumThroughput; attempt++ {
		_, err := pipeline.Execute(context.Background(), failingOperation)
		if !errors.Is(err, ErrTransient) {
			t.Fatalf("failure %d returned %v, want ErrTransient", attempt, err)
		}
		if got := invocations.Load(); got != attempt {
			t.Fatalf("after failure %d operation invocations = %d, want %d", attempt, got, attempt)
		}
	}

	invocationsBeforeRejectedCall := invocations.Load()
	result, err := pipeline.Execute(context.Background(), func(context.Context) ([]byte, error) {
		invocations.Add(1)
		return []byte("unexpected success"), nil
	})

	if !errors.Is(err, circuitbreaker.ErrOpen) {
		t.Fatalf("call after minimum-throughput failures returned %v, want circuitbreaker.ErrOpen", err)
	}
	if result != nil {
		t.Fatalf("rejected call result = %q, want nil", result)
	}
	if got := invocations.Load(); got != invocationsBeforeRejectedCall {
		t.Fatalf("open circuit invoked operation: invocations = %d, want %d", got, invocationsBeforeRejectedCall)
	}
}
