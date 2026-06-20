package metrics

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	ResultOK        = "ok"
	ResultDuplicate = "duplicate"
	ResultInvalid   = "invalid"
)

type Metrics interface {
	GuestRegistered(ctx context.Context, result string)
	IDCheckBatch(ctx context.Context, batchSize int)
}

type otelMetrics struct {
	registered   metric.Int64Counter
	idCheckBatch metric.Int64Histogram
}

func New(meterName string) (Metrics, error) {
	meter := otel.Meter(meterName)

	registered, err := meter.Int64Counter(
		"shop.guest.registered",
		metric.WithUnit("{guests}"),
		metric.WithDescription("Guest registration attempts by result"),
	)
	if err != nil {
		return nil, fmt.Errorf("create registered counter: %w", err)
	}

	idCheckBatch, err := meter.Int64Histogram(
		"shop.guest.id_check_batch_size",
		metric.WithUnit("{ids}"),
		metric.WithDescription("Distribution of guest ID batch sizes passed to ExistingIDs"),
	)
	if err != nil {
		return nil, fmt.Errorf("create id_check_batch_size histogram: %w", err)
	}

	return &otelMetrics{
		registered:   registered,
		idCheckBatch: idCheckBatch,
	}, nil
}

func (m *otelMetrics) GuestRegistered(ctx context.Context, result string) {
	m.registered.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *otelMetrics) IDCheckBatch(ctx context.Context, batchSize int) {
	m.idCheckBatch.Record(ctx, int64(batchSize))
}

// RegisterOutboxGauges publishes point-in-time gauges for the outbox backlog:
// outbox_pending_messages (drainable rows) and outbox_dead_messages (rows
// parked after exhausting publish retries — non-zero means stranded messages).
func RegisterOutboxGauges(meterName string, pending, dead func(context.Context) (int64, error)) error {
	meter := otel.Meter(meterName)
	if _, err := meter.Int64ObservableGauge("outbox_pending_messages",
		metric.WithDescription("Current number of unpublished (drainable) outbox messages"),
		metric.WithInt64Callback(observeOutbox(meterName, pending)),
	); err != nil {
		return fmt.Errorf("register outbox_pending_messages: %w", err)
	}
	if _, err := meter.Int64ObservableGauge("outbox_dead_messages",
		metric.WithDescription("Current number of outbox messages parked as dead after exhausting publish retries"),
		metric.WithInt64Callback(observeOutbox(meterName, dead)),
	); err != nil {
		return fmt.Errorf("register outbox_dead_messages: %w", err)
	}
	return nil
}

func observeOutbox(service string, count func(context.Context) (int64, error)) metric.Int64Callback {
	return func(ctx context.Context, observer metric.Int64Observer) error {
		n, err := count(ctx)
		if err != nil {
			return err
		}
		observer.Observe(n, metric.WithAttributes(
			attribute.String("team", "team-04"),
			attribute.String("service", service),
		))
		return nil
	}
}

type NoOp struct{}

func (NoOp) GuestRegistered(context.Context, string) {}
func (NoOp) IDCheckBatch(context.Context, int)       {}
