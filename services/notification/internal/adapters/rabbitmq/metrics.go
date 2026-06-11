package rabbitmq

import (
	"context"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	StatusSuccess = "success"
	StatusFailure = "failure"
)

type Recorder interface {
	AddConsumed(ctx context.Context, n int64, status string)
	RecordProcessingDuration(ctx context.Context, duration time.Duration)
	AddDeadLettered(ctx context.Context, n int64)
}

type Metrics struct {
	consumed           metric.Int64Counter
	processingDuration metric.Float64Histogram
	deadLettered       metric.Int64Counter
}

type NoopRecorder struct{}

func NewMetrics(meter metric.Meter) (Metrics, error) {
	consumed, err := meter.Int64Counter("messages_consumed_total",
		metric.WithDescription("Total RabbitMQ booking message consume attempts by notification-service"),
	)
	if err != nil {
		return Metrics{}, err
	}

	processingDuration, err := meter.Float64Histogram("messages_processing_duration_seconds",
		metric.WithDescription("Notification RabbitMQ message processing duration"),
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(
			0.0001, 0.00025, 0.0005,
			0.001, 0.0025, 0.005,
			0.01, 0.025, 0.05,
			0.1, 0.25, 0.5, 1,
		),
	)
	if err != nil {
		return Metrics{}, err
	}

	deadLettered, err := meter.Int64Counter("messages_dead_lettered_total",
		metric.WithDescription("Total RabbitMQ booking messages dead-lettered by notification-service"),
	)
	if err != nil {
		return Metrics{}, err
	}

	return Metrics{
		consumed:           consumed,
		processingDuration: processingDuration,
		deadLettered:       deadLettered,
	}, nil
}

func (m Metrics) AddConsumed(ctx context.Context, n int64, status string) {
	m.consumed.Add(ctx, n, metric.WithAttributes(append(messageAttrs(), attribute.String("status", status))...))
}

func (m Metrics) RecordProcessingDuration(ctx context.Context, duration time.Duration) {
	m.processingDuration.Record(ctx, duration.Seconds(), metric.WithAttributes(messageAttrs()...))
}

func (m Metrics) AddDeadLettered(ctx context.Context, n int64) {
	m.deadLettered.Add(ctx, n, metric.WithAttributes(messageAttrs()...))
}

func (NoopRecorder) AddConsumed(context.Context, int64, string) {}

func (NoopRecorder) RecordProcessingDuration(context.Context, time.Duration) {}

func (NoopRecorder) AddDeadLettered(context.Context, int64) {}

func messageAttrs() []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String("team", "team-04"),
		attribute.String("service", "notification-service"),
		attribute.String("queue", contract.Queue),
	}
}
