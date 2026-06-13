package app

import (
	"context"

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

	return Metrics{
		BookingsCreated:   created,
		BookingsConfirmed: confirmed,
		BookingPriceCents: price,
		MessagesPublished: published,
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

func messagePublishAttrs(status string) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String("team", "team-04"),
		attribute.String("service", MeterName),
		attribute.String("queue", contract.Queue),
		attribute.String("status", status),
	}
}
