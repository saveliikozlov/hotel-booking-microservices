package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestMessagePublishMetricsUseRequiredLabels(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(mp)
	t.Cleanup(func() { otel.SetMeterProvider(noop.NewMeterProvider()) })

	metrics, err := app.NewMetrics()
	if err != nil {
		t.Fatalf("NewMetrics: %v", err)
	}

	ctx := context.Background()
	metrics.AddPublished(ctx, 2)
	metrics.AddFailed(ctx, 1)

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	published := findMetric(t, rm, "messages_published_total")
	sum, ok := published.(metricdata.Sum[int64])
	if !ok {
		t.Fatalf("messages_published_total is %T, want int64 sum", published)
	}
	assertDataPoint(t, sum.DataPoints, 2, map[string]string{
		"team":    "team-04",
		"service": app.MeterName,
		"queue":   contract.Queue,
		"status":  "success",
	})
	assertDataPoint(t, sum.DataPoints, 1, map[string]string{
		"team":    "team-04",
		"service": app.MeterName,
		"queue":   contract.Queue,
		"status":  "failure",
	})
	assertMetricAbsent(t, rm, "messages_publish_failures_total")
}

func TestSagaMetricsUseRequiredNamesAndLabels(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(mp)
	t.Cleanup(func() { otel.SetMeterProvider(noop.NewMeterProvider()) })

	metrics, err := app.NewMetrics()
	if err != nil {
		t.Fatalf("NewMetrics: %v", err)
	}

	ctx := context.Background()
	metrics.AddSagaStarted(ctx)
	metrics.RecordSagaStep(ctx, "reserve_room", 1500*time.Millisecond)
	metrics.AddSagaCompensation(ctx, "release_room")
	metrics.AddSagaCompleted(ctx, "compensated", 3*time.Second)

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	started := findMetric(t, rm, "saga_started_total").(metricdata.Sum[int64])
	assertDataPoint(t, started.DataPoints, 1, map[string]string{
		"team":      "team-04",
		"saga_type": "booking",
	})
	completed := findMetric(t, rm, "saga_completed_total").(metricdata.Sum[int64])
	assertDataPoint(t, completed.DataPoints, 1, map[string]string{
		"team":      "team-04",
		"saga_type": "booking",
		"outcome":   "compensated",
	})
	compensations := findMetric(t, rm, "saga_compensations_total").(metricdata.Sum[int64])
	assertDataPoint(t, compensations.DataPoints, 1, map[string]string{
		"team":      "team-04",
		"saga_type": "booking",
		"step":      "release_room",
	})
	assertHistogramAttrs(t, findMetric(t, rm, "saga_step_duration_seconds"), map[string]string{
		"team":      "team-04",
		"saga_type": "booking",
		"step":      "reserve_room",
	})
	assertHistogramAttrs(t, findMetric(t, rm, "saga_duration_seconds"), map[string]string{
		"team":      "team-04",
		"saga_type": "booking",
		"outcome":   "compensated",
	})
}

func TestRegisterSagaActiveGaugeObservesCount(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	meter := mp.Meter("test")

	if err := app.RegisterSagaActiveGauge(meter, func(context.Context) (int64, error) {
		return 3, nil
	}); err != nil {
		t.Fatalf("RegisterSagaActiveGauge: %v", err)
	}

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	active := findMetric(t, rm, "saga_active")
	gauge, ok := active.(metricdata.Gauge[int64])
	if !ok || len(gauge.DataPoints) == 0 {
		t.Fatalf("saga_active is %T, want int64 gauge", active)
	}
	if gauge.DataPoints[0].Value != 3 {
		t.Fatalf("saga_active = %d, want 3", gauge.DataPoints[0].Value)
	}
	assertAttributes(t, gauge.DataPoints[0].Attributes, map[string]string{
		"team":      "team-04",
		"saga_type": "booking",
	})
}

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
	var attrs attribute.Set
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
			attrs = gauge.DataPoints[0].Attributes
		}
	}
	if got != 7 {
		t.Errorf("outbox_pending_messages = %d, want 7", got)
	}
	assertAttributes(t, attrs, map[string]string{
		"team":    "team-04",
		"service": app.MeterName,
	})
}

func findMetric(t *testing.T, rm metricdata.ResourceMetrics, name string) metricdata.Aggregation {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == name {
				return m.Data
			}
		}
	}
	t.Fatalf("metric %q not found", name)
	return nil
}

func assertMetricAbsent(t *testing.T, rm metricdata.ResourceMetrics, name string) {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name == name {
				t.Fatalf("metric %q should not be emitted", name)
			}
		}
	}
}

func assertDataPoint(t *testing.T, points []metricdata.DataPoint[int64], value int64, attrs map[string]string) {
	t.Helper()
	for _, point := range points {
		if point.Value != value {
			continue
		}
		if attributesMatch(point.Attributes, attrs) {
			return
		}
	}
	t.Fatalf("datapoint value=%d attrs=%v not found", value, attrs)
}

func assertHistogramAttrs(t *testing.T, data metricdata.Aggregation, attrs map[string]string) {
	t.Helper()
	hist, ok := data.(metricdata.Histogram[float64])
	if !ok || len(hist.DataPoints) == 0 {
		t.Fatalf("metric is %T, want float64 histogram", data)
	}
	for _, point := range hist.DataPoints {
		if attributesMatch(point.Attributes, attrs) {
			return
		}
	}
	t.Fatalf("histogram attrs %v not found", attrs)
}

func assertAttributes(t *testing.T, attrs attribute.Set, want map[string]string) {
	t.Helper()
	if !attributesMatch(attrs, want) {
		t.Fatalf("attributes do not match: want %v", want)
	}
}

func attributesMatch(attrs attribute.Set, want map[string]string) bool {
	for key, value := range want {
		got, ok := attrs.Value(attribute.Key(key))
		if !ok || got.AsString() != value {
			return false
		}
	}
	return true
}
