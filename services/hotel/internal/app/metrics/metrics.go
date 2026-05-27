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

type NoOp struct{}

func (NoOp) RoomCreated(context.Context, string, int) {}
