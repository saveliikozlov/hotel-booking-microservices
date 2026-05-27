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

type NoOp struct{}

func (NoOp) GuestRegistered(context.Context, string) {}
func (NoOp) IDCheckBatch(context.Context, int)       {}
