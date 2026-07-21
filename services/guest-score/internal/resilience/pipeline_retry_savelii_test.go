package resilience

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestSaveliiRetry503TwiceThen200InvokesOperationThreeTimes(t *testing.T) {
	settings := DefaultSettings()
	settings.MaxRetries = 2
	settings.RetryDelay = time.Nanosecond
	settings.MaxRetryDelay = time.Nanosecond
	settings.RetryJitterFactor = 0

	pipeline := New("transient-dependency", settings)
	invocations := 0

	result, err := pipeline.Execute(context.Background(), func(context.Context) ([]byte, error) {
		invocations++
		if invocations <= 2 {
			return nil, fmt.Errorf("upstream status 503: %w", ErrTransient)
		}
		return []byte("200"), nil
	})
	if err != nil {
		t.Fatalf("Execute returned %v, want success", err)
	}
	if string(result) != "200" {
		t.Fatalf("result = %q, want 200", result)
	}
	if invocations != 3 {
		t.Fatalf("operation invocations = %d, want 3", invocations)
	}
}
