package resilience

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/circuitbreaker"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
	"github.com/failsafe-go/failsafe-go/timeout"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const TracerName = "guest-score-service"

var ErrTransient = errors.New("transient dependency failure")

type Settings struct {
	MaxRetries                   int
	RetryDelay                   time.Duration
	MaxRetryDelay                time.Duration
	RetryJitterFactor            float64
	PerAttemptTimeout            time.Duration
	TotalRequestTimeout          time.Duration
	CircuitBreakerFailureRate    float64
	CircuitBreakerMinThroughput  uint
	CircuitBreakerSamplingPeriod time.Duration
	CircuitBreakerOpenDuration   time.Duration
}

func DefaultSettings() Settings {
	return Settings{
		MaxRetries:                   3,
		RetryDelay:                   200 * time.Millisecond,
		MaxRetryDelay:                time.Second,
		RetryJitterFactor:            0.25,
		PerAttemptTimeout:            2 * time.Second,
		TotalRequestTimeout:          5 * time.Second,
		CircuitBreakerFailureRate:    0.5,
		CircuitBreakerMinThroughput:  5,
		CircuitBreakerSamplingPeriod: 10 * time.Second,
		CircuitBreakerOpenDuration:   15 * time.Second,
	}
}

type Pipeline struct {
	dependency string
	executor   failsafe.Executor[[]byte]
	tracer     trace.Tracer
}

func New(dependency string, settings Settings) *Pipeline {
	handled := func(_ []byte, err error) bool {
		return errors.Is(err, ErrTransient) || errors.Is(err, timeout.ErrExceeded)
	}
	retry := retrypolicy.NewBuilder[[]byte]().
		HandleIf(handled).
		WithMaxRetries(settings.MaxRetries).
		WithBackoff(settings.RetryDelay, settings.MaxRetryDelay).
		WithJitterFactor(settings.RetryJitterFactor).
		Build()
	breaker := circuitbreaker.NewBuilder[[]byte]().
		HandleIf(handled).
		WithFailureRateThreshold(
			settings.CircuitBreakerFailureRate,
			settings.CircuitBreakerMinThroughput,
			settings.CircuitBreakerSamplingPeriod,
		).
		WithDelay(settings.CircuitBreakerOpenDuration).
		OnStateChanged(func(event circuitbreaker.StateChangedEvent) {
			slog.Info("circuit breaker state changed",
				"dependency", dependency,
				"previous_state", event.OldState.String(),
				"state", event.NewState.String(),
				"executions", event.Metrics().Executions(),
				"failures", event.Metrics().Failures(),
				"failure_rate", event.Metrics().FailureRate(),
			)
		}).
		Build()
	return &Pipeline{
		dependency: dependency,
		executor: failsafe.With(
			timeout.New[[]byte](settings.TotalRequestTimeout),
			retry,
			breaker,
			timeout.New[[]byte](settings.PerAttemptTimeout),
		),
		tracer: otel.Tracer(TracerName),
	}
}

func (p *Pipeline) Execute(ctx context.Context, fn func(context.Context) ([]byte, error)) ([]byte, error) {
	return p.executor.WithContext(ctx).GetWithExecution(func(exec failsafe.Execution[[]byte]) ([]byte, error) {
		attemptCtx, span := p.tracer.Start(exec.Context(), "dependency.request.attempt", trace.WithAttributes(
			attribute.String("resilience.layer", "application"),
			attribute.String("server.service", p.dependency),
			attribute.Int("retry.attempt", exec.Attempts()),
			attribute.Bool("retry.is_retry", exec.IsRetry()),
		))
		result, err := fn(attemptCtx)
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
		return result, err
	})
}
