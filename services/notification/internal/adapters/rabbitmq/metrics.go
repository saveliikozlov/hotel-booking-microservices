package rabbitmq

import (
	"context"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	ResultSuccess      = "success"
	ResultDeadLettered = "dead_lettered"
)

type Recorder interface {
	AddConsumed(ctx context.Context, n int64)
	RecordProcessingDuration(ctx context.Context, duration time.Duration, result string)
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
		metric.WithDescription("Total RabbitMQ booking messages successfully consumed by notification-service"),
	)
	if err != nil {
		return Metrics{}, err
	}

	processingDuration, err := meter.Float64Histogram("messages_processing_duration_seconds",
		metric.WithDescription("Notification RabbitMQ message processing duration"),
		metric.WithUnit("s"),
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

func (m Metrics) AddConsumed(ctx context.Context, n int64) {
	m.consumed.Add(ctx, n, metric.WithAttributes(eventTypeAttr()))
}

func (m Metrics) RecordProcessingDuration(ctx context.Context, duration time.Duration, result string) {
	m.processingDuration.Record(ctx, duration.Seconds(), metric.WithAttributes(
		eventTypeAttr(),
		attribute.String("result", result),
	))
}

func (m Metrics) AddDeadLettered(ctx context.Context, n int64) {
	m.deadLettered.Add(ctx, n, metric.WithAttributes(eventTypeAttr()))
}

func (NoopRecorder) AddConsumed(context.Context, int64) {}

func (NoopRecorder) RecordProcessingDuration(context.Context, time.Duration, string) {}

func (NoopRecorder) AddDeadLettered(context.Context, int64) {}

func eventTypeAttr() attribute.KeyValue {
	return attribute.String("event_type", contract.EventType)
}
