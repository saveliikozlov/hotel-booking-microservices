package app

import (
	"context"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const MeterName = "booking-service"

type Metrics struct {
	BookingsCreated   metric.Int64Counter
	BookingsConfirmed metric.Int64Counter
	BookingPriceCents metric.Int64Histogram
	MessagesPublished metric.Int64Counter
	SagaStarted       metric.Int64Counter
	SagaCompleted     metric.Int64Counter
	SagaStepDuration  metric.Float64Histogram
	SagaCompensations metric.Int64Counter
	SagaDuration      metric.Float64Histogram
}

func NewMetrics() (Metrics, error) {
	meter := otel.Meter(MeterName)

	created, err := meter.Int64Counter("bookings_created_total",
		metric.WithDescription("Total number of bookings successfully created"),
	)
	if err != nil {
		return Metrics{}, err
	}

	confirmed, err := meter.Int64Counter("bookings_confirmed_total",
		metric.WithDescription("Total number of bookings successfully confirmed"),
	)
	if err != nil {
		return Metrics{}, err
	}

	price, err := meter.Int64Histogram("booking_total_price_cents",
		metric.WithDescription("Total price of created bookings in cents"),
		metric.WithUnit("cents"),
	)
	if err != nil {
		return Metrics{}, err
	}

	published, err := meter.Int64Counter("messages_published_total",
		metric.WithDescription("Total outbox message publish attempts to RabbitMQ"),
	)
	if err != nil {
		return Metrics{}, err
	}

	sagaStarted, err := meter.Int64Counter("saga_started_total",
		metric.WithDescription("Total number of booking sagas started"),
	)
	if err != nil {
		return Metrics{}, err
	}

	sagaCompleted, err := meter.Int64Counter("saga_completed_total",
		metric.WithDescription("Total number of booking sagas that reached a terminal outcome"),
	)
	if err != nil {
		return Metrics{}, err
	}

	sagaStepDuration, err := meter.Float64Histogram("saga_step_duration_seconds",
		metric.WithDescription("Duration of each booking saga step"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return Metrics{}, err
	}

	sagaCompensations, err := meter.Int64Counter("saga_compensations_total",
		metric.WithDescription("Total number of booking saga compensations"),
	)
	if err != nil {
		return Metrics{}, err
	}

	sagaDuration, err := meter.Float64Histogram("saga_duration_seconds",
		metric.WithDescription("End-to-end duration of completed booking sagas"),
		metric.WithUnit("s"),
	)
	if err != nil {
		return Metrics{}, err
	}

	return Metrics{
		BookingsCreated:   created,
		BookingsConfirmed: confirmed,
		BookingPriceCents: price,
		MessagesPublished: published,
		SagaStarted:       sagaStarted,
		SagaCompleted:     sagaCompleted,
		SagaStepDuration:  sagaStepDuration,
		SagaCompensations: sagaCompensations,
		SagaDuration:      sagaDuration,
	}, nil
}

func (m Metrics) AddPublished(ctx context.Context, n int64) {
	m.MessagesPublished.Add(ctx, n, metric.WithAttributes(messagePublishAttrs("success")...))
}

func (m Metrics) AddFailed(ctx context.Context, n int64) {
	m.MessagesPublished.Add(ctx, n, metric.WithAttributes(messagePublishAttrs("failure")...))
}

func RegisterOutboxPendingGauge(meter metric.Meter, count func(context.Context) (int64, error)) error {
	_, err := meter.Int64ObservableGauge("outbox_pending_messages",
		metric.WithDescription("Current number of unpublished outbox messages"),
		metric.WithInt64Callback(func(ctx context.Context, observer metric.Int64Observer) error {
			n, err := count(ctx)
			if err != nil {
				return err
			}
			observer.Observe(n, metric.WithAttributes(
				attribute.String("team", "team-04"),
				attribute.String("service", MeterName),
			))
			return nil
		}),
	)
	return err
}

func RegisterOutboxDeadGauge(meter metric.Meter, count func(context.Context) (int64, error)) error {
	_, err := meter.Int64ObservableGauge("outbox_dead_messages",
		metric.WithDescription("Current number of outbox messages parked as dead after exhausting publish retries"),
		metric.WithInt64Callback(func(ctx context.Context, observer metric.Int64Observer) error {
			n, err := count(ctx)
			if err != nil {
				return err
			}
			observer.Observe(n, metric.WithAttributes(
				attribute.String("team", "team-04"),
				attribute.String("service", MeterName),
			))
			return nil
		}),
	)
	return err
}

func RegisterSagaActiveGauge(meter metric.Meter, count func(context.Context) (int64, error)) error {
	_, err := meter.Int64ObservableGauge("saga_active",
		metric.WithDescription("Current number of active booking sagas"),
		metric.WithInt64Callback(func(ctx context.Context, observer metric.Int64Observer) error {
			n, err := count(ctx)
			if err != nil {
				return err
			}
			observer.Observe(n, metric.WithAttributes(sagaAttrs()...))
			return nil
		}),
	)
	return err
}

func messagePublishAttrs(status string) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String("team", "team-04"),
		attribute.String("service", MeterName),
		attribute.String("queue", contract.Queue),
		attribute.String("status", status),
	}
}

func (m Metrics) AddSagaStarted(ctx context.Context) {
	m.SagaStarted.Add(ctx, 1, metric.WithAttributes(sagaAttrs()...))
}

func (m Metrics) AddSagaCompleted(ctx context.Context, outcome string, duration time.Duration) {
	attrs := append(sagaAttrs(), attribute.String("outcome", outcome))
	m.SagaCompleted.Add(ctx, 1, metric.WithAttributes(attrs...))
	m.SagaDuration.Record(ctx, duration.Seconds(), metric.WithAttributes(attrs...))
}

func (m Metrics) RecordSagaStep(ctx context.Context, step string, duration time.Duration) {
	attrs := append(sagaAttrs(), attribute.String("step", step))
	m.SagaStepDuration.Record(ctx, duration.Seconds(), metric.WithAttributes(attrs...))
}

func (m Metrics) AddSagaCompensation(ctx context.Context, step string) {
	attrs := append(sagaAttrs(), attribute.String("step", step))
	m.SagaCompensations.Add(ctx, 1, metric.WithAttributes(attrs...))
}

func sagaAttrs() []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String("team", "team-04"),
		attribute.String("saga_type", "booking"),
	}
}
