package rabbitmq

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestMetricsRecordConsumerInstruments(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	metrics, err := NewMetrics(mp.Meter("notification-test"))
	if err != nil {
		t.Fatalf("NewMetrics: %v", err)
	}

	ctx := context.Background()
	metrics.AddConsumed(ctx, 2, StatusSuccess)
	metrics.AddConsumed(ctx, 1, StatusFailure)
	metrics.RecordProcessingDuration(ctx, 1500*time.Millisecond)
	metrics.AddDeadLettered(ctx, 1)

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	assertInt64Sum(t, rm, "messages_consumed_total", 2, map[string]string{
		"team":    "team-04",
		"service": "notification-service",
		"queue":   contract.Queue,
		"status":  StatusSuccess,
	})
	assertInt64Sum(t, rm, "messages_consumed_total", 1, map[string]string{
		"team":    "team-04",
		"service": "notification-service",
		"queue":   contract.Queue,
		"status":  StatusFailure,
	})
	assertFloat64Histogram(t, rm, "messages_processing_duration_seconds", 1, 1.5, map[string]string{
		"team":    "team-04",
		"service": "notification-service",
		"queue":   contract.Queue,
	}, []float64{
		0.0001, 0.00025, 0.0005,
		0.001, 0.0025, 0.005,
		0.01, 0.025, 0.05,
		0.1, 0.25, 0.5, 1,
	})
	assertInt64Sum(t, rm, "messages_dead_lettered_total", 1, map[string]string{
		"team":    "team-04",
		"service": "notification-service",
		"queue":   contract.Queue,
	})
}

func assertInt64Sum(t *testing.T, rm metricdata.ResourceMetrics, name string, value int64, attrs map[string]string) {
	t.Helper()
	data := findMetric(t, rm, name)
	sum, ok := data.(metricdata.Sum[int64])
	if !ok || len(sum.DataPoints) == 0 {
		t.Fatalf("%s is not an int64 sum with data points", name)
	}
	for _, dp := range sum.DataPoints {
		if dp.Value == value && attributesMatch(dp.Attributes, attrs) {
			return
		}
	}
	t.Fatalf("%s value=%d attrs=%v not found", name, value, attrs)
}

func assertFloat64Histogram(t *testing.T, rm metricdata.ResourceMetrics, name string, count uint64, sum float64, attrs map[string]string, bounds []float64) {
	t.Helper()
	data := findMetric(t, rm, name)
	histogram, ok := data.(metricdata.Histogram[float64])
	if !ok || len(histogram.DataPoints) == 0 {
		t.Fatalf("%s is not a float64 histogram with data points", name)
	}
	dp := histogram.DataPoints[0]
	if dp.Count != count {
		t.Fatalf("%s count = %d, want %d", name, dp.Count, count)
	}
	if dp.Sum != sum {
		t.Fatalf("%s sum = %f, want %f", name, dp.Sum, sum)
	}
	if !reflect.DeepEqual(dp.Bounds, bounds) {
		t.Fatalf("%s bounds = %v, want %v", name, dp.Bounds, bounds)
	}
	assertAttributes(t, dp.Attributes, attrs)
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

func assertAttributes(t *testing.T, attrs attribute.Set, want map[string]string) {
	t.Helper()
	for key, value := range want {
		got, ok := attrs.Value(attribute.Key(key))
		if !ok {
			t.Fatalf("attribute %q not found", key)
		}
		if got.AsString() != value {
			t.Fatalf("attribute %q = %q, want %q", key, got.AsString(), value)
		}
	}
	for _, forbidden := range []attribute.Key{"event_type", "result"} {
		if _, ok := attrs.Value(forbidden); ok {
			t.Fatalf("unexpected attribute %q found", forbidden)
		}
	}
}

func attributesMatch(attrs attribute.Set, want map[string]string) bool {
	for key, value := range want {
		got, ok := attrs.Value(attribute.Key(key))
		if !ok || got.AsString() != value {
			return false
		}
	}
	for _, forbidden := range []attribute.Key{"event_type", "result"} {
		if _, ok := attrs.Value(forbidden); ok {
			return false
		}
	}
	return true
}
