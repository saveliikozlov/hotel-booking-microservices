package rabbitmq

import (
	"context"
	"testing"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func TestBuildPublishingSetsHeadersAndProps(t *testing.T) {
	cid := "corr-123"
	id := uuid.New()
	msg := app.OutboxMessage{
		ID:            id,
		EventType:     contract.EventType,
		Payload:       []byte(`{"bookingId":"x"}`),
		CorrelationID: &cid,
	}

	ctx := contextWithSpanContext()
	pub := buildPublishing(ctx, msg)

	if pub.ContentType != "application/json" {
		t.Errorf("ContentType = %q, want application/json", pub.ContentType)
	}
	if pub.DeliveryMode != amqp.Persistent {
		t.Errorf("DeliveryMode = %d, want %d (persistent)", pub.DeliveryMode, amqp.Persistent)
	}
	if pub.MessageId != id.String() {
		t.Errorf("MessageId = %q, want %q", pub.MessageId, id.String())
	}
	if string(pub.Body) != `{"bookingId":"x"}` {
		t.Errorf("Body = %q, want the payload", pub.Body)
	}
	if got := pub.Headers[contract.HeaderEventType]; got != contract.EventType {
		t.Errorf("event_type header = %v, want %q", got, contract.EventType)
	}
	if got := pub.Headers[contract.HeaderTraceparent]; got != traceparentFromContext(ctx) {
		t.Errorf("traceparent header = %v, want %q", got, traceparentFromContext(ctx))
	}
	if got := pub.Headers[contract.HeaderCorrelationID]; got != cid {
		t.Errorf("correlation_id header = %v, want %q", got, cid)
	}
}

func TestBuildPublishingOmitsNilHeaders(t *testing.T) {
	msg := app.OutboxMessage{
		ID:        uuid.New(),
		EventType: contract.EventType,
		Payload:   []byte(`{}`),
	}

	pub := buildPublishing(context.Background(), msg)

	if _, ok := pub.Headers[contract.HeaderTraceparent]; ok {
		t.Error("traceparent header should be absent when nil")
	}
	if _, ok := pub.Headers[contract.HeaderCorrelationID]; ok {
		t.Error("correlation_id header should be absent when nil")
	}
	if got := pub.Headers[contract.HeaderEventType]; got != contract.EventType {
		t.Errorf("event_type header = %v, want %q", got, contract.EventType)
	}
}

func TestBuildPublishingInjectsActiveTraceparent(t *testing.T) {
	msg := app.OutboxMessage{
		ID:        uuid.New(),
		EventType: contract.EventType,
		Payload:   []byte(`{}`),
	}
	ctx := contextWithSpanContext()

	pub := buildPublishing(ctx, msg)

	if got := pub.Headers[contract.HeaderTraceparent]; got != traceparentFromContext(ctx) {
		t.Errorf("traceparent header = %v, want %q", got, traceparentFromContext(ctx))
	}
}

func TestBuildPublishingUsesMessageRoutingMetadata(t *testing.T) {
	id := uuid.New()
	corr := "corr-123"
	msg := app.OutboxMessage{
		ID:            id,
		EventType:     contract.EventReserveRoom,
		Exchange:      contract.SagaExchange,
		RoutingKey:    contract.EventReserveRoom,
		Payload:       []byte(`{"bookingId":"x"}`),
		CorrelationID: &corr,
	}
	pub := buildPublishing(context.Background(), msg)
	if pub.MessageId != id.String() {
		t.Fatalf("MessageId = %q", pub.MessageId)
	}
	if pub.Headers[contract.HeaderEventType] != contract.EventReserveRoom {
		t.Fatalf("event_type header = %v", pub.Headers[contract.HeaderEventType])
	}
	if pub.Headers[contract.HeaderCorrelationID] != corr {
		t.Fatalf("correlation header = %v", pub.Headers[contract.HeaderCorrelationID])
	}
}

func contextWithSpanContext() context.Context {
	traceID := trace.TraceID{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x10, 0x11, 0x12, 0x13, 0x14, 0x15, 0x16}
	spanID := trace.SpanID{0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28}
	spanContext := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	})
	return trace.ContextWithSpanContext(context.Background(), spanContext)
}

func traceparentFromContext(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	return carrier.Get(contract.HeaderTraceparent)
}
