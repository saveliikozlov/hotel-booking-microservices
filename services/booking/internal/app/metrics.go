package app

import (
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

const MeterName = "booking-service"

type Metrics struct {
	BookingsCreated   metric.Int64Counter
	BookingsConfirmed metric.Int64Counter
	BookingPriceCents metric.Int64Histogram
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

	return Metrics{
		BookingsCreated:   created,
		BookingsConfirmed: confirmed,
		BookingPriceCents: price,
	}, nil
}
