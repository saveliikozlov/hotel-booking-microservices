package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

func TestGatewayResourceUsesServiceName(t *testing.T) {
	res, err := newGatewayResource(context.Background())
	if err != nil {
		t.Fatalf("new resource: %v", err)
	}

	value, ok := res.Set().Value(semconv.ServiceNameKey)
	if !ok {
		t.Fatal("service.name resource attribute is missing")
	}
	if got := value.AsString(); got != gatewayServiceName {
		t.Fatalf("service.name = %q, want %q", got, gatewayServiceName)
	}
}

func TestGatewayHTTPMiddlewareRecordsRequestDuration(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() {
		if err := provider.Shutdown(context.Background()); err != nil {
			t.Errorf("shutdown meter provider: %v", err)
		}
	})

	handler := gatewayHTTPMiddleware(otelhttp.WithMeterProvider(provider))(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
	)
	request := httptest.NewRequest(http.MethodGet, "/api/rooms", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
	}

	var collected metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &collected); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}

	for _, scope := range collected.ScopeMetrics {
		for _, metric := range scope.Metrics {
			if metric.Name != "http.server.request.duration" {
				continue
			}
			histogram, ok := metric.Data.(metricdata.Histogram[float64])
			if !ok {
				t.Fatalf("request duration data type = %T, want float64 histogram", metric.Data)
			}
			if len(histogram.DataPoints) != 1 || histogram.DataPoints[0].Count != 1 {
				t.Fatalf("request duration data points = %+v, want one recorded request", histogram.DataPoints)
			}
			return
		}
	}

	t.Fatal("http.server.request.duration metric was not recorded")
}
