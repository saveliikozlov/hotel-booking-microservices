package metrics

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type Metrics interface {
	RoomCreated(ctx context.Context, roomType string, priceCents int)
}

type otelMetrics struct {
	roomsCreated metric.Int64Counter
	roomPrice    metric.Int64Histogram
}

func New(meterName string) (Metrics, error) {
	meter := otel.Meter(meterName)

	roomsCreated, err := meter.Int64Counter(
		"shop.hotel.rooms_created",
		metric.WithUnit("{rooms}"),
		metric.WithDescription("Rooms successfully created"),
	)
	if err != nil {
		return nil, fmt.Errorf("create rooms_created counter: %w", err)
	}

	roomPrice, err := meter.Int64Histogram(
		"shop.hotel.room_price_cents",
		metric.WithUnit("cents"),
		metric.WithDescription("Distribution of room prices at creation time"),
	)
	if err != nil {
		return nil, fmt.Errorf("create room_price histogram: %w", err)
	}

	return &otelMetrics{
		roomsCreated: roomsCreated,
		roomPrice:    roomPrice,
	}, nil
}

func (m *otelMetrics) RoomCreated(ctx context.Context, roomType string, priceCents int) {
	attrs := metric.WithAttributes(attribute.String("room_type", roomType))
	m.roomsCreated.Add(ctx, 1, attrs)
	m.roomPrice.Record(ctx, int64(priceCents), attrs)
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

func (NoOp) RoomCreated(context.Context, string, int) {}
