package app_test

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestRegisterOutboxPendingGaugeObservesCount(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	if err := app.RegisterOutboxPendingGauge(meter, func(context.Context) (int64, error) {
		return 7, nil
	}); err != nil {
		t.Fatalf("RegisterOutboxPendingGauge: %v", err)
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	var got int64 = -1
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "outbox_pending_messages" {
				continue
			}
			gauge, ok := m.Data.(metricdata.Gauge[int64])
			if !ok || len(gauge.DataPoints) == 0 {
				t.Fatalf("outbox_pending_messages is not an int64 gauge with data points")
			}
			got = gauge.DataPoints[0].Value
		}
	}
	if got != 7 {
		t.Errorf("outbox_pending_messages = %d, want 7", got)
	}
}
