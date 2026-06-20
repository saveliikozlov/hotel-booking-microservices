//go:build integration

package rabbitmq_test

import (
	"context"
	"testing"
	"time"

	bookingrabbit "github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/adapters/rabbitmq"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	tcrabbitmq "github.com/testcontainers/testcontainers-go/modules/rabbitmq"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

func TestPublisherDeliversConfirmedMessage(t *testing.T) {
	ctx := context.Background()
	traceID := trace.TraceID{0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa, 0xaa}
	spanID := trace.SpanID{0xbb, 0xbb, 0xbb, 0xbb, 0xbb, 0xbb, 0xbb, 0xbb}
	ctx = trace.ContextWithSpanContext(ctx, trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	}))

	ctr, err := tcrabbitmq.Run(ctx, "rabbitmq:3.13-management-alpine")
	if err != nil {
		t.Fatalf("start rabbitmq container: %v", err)
	}
	t.Cleanup(func() { _ = ctr.Terminate(context.Background()) })

	amqpURL, err := ctr.AmqpURL(ctx)
	if err != nil {
		t.Fatalf("amqp url: %v", err)
	}
	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	setupCh, err := conn.Channel()
	if err != nil {
		t.Fatalf("setup channel: %v", err)
	}
	if err := setupCh.ExchangeDeclare(contract.Exchange, "topic", true, false, false, false, nil); err != nil {
		t.Fatalf("declare exchange: %v", err)
	}
	if _, err := setupCh.QueueDeclare(contract.Queue, true, false, false, false, nil); err != nil {
		t.Fatalf("declare queue: %v", err)
	}
	if err := setupCh.QueueBind(contract.Queue, contract.RoutingKey, contract.Exchange, false, nil); err != nil {
		t.Fatalf("bind queue: %v", err)
	}
	_ = setupCh.Close()

	cid := "corr-int"
	body := []byte(`{"bookingId":"int-1"}`)
	publisher := bookingrabbit.NewPublisher(conn)
	if err := publisher.Publish(ctx, app.OutboxMessage{
		ID:            uuid.New(),
		EventType:     contract.EventType,
		Exchange:      contract.Exchange,
		RoutingKey:    contract.RoutingKey,
		Payload:       body,
		CorrelationID: &cid,
	}); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	getCh, err := conn.Channel()
	if err != nil {
		t.Fatalf("get channel: %v", err)
	}
	t.Cleanup(func() { _ = getCh.Close() })

	msg := getWithin(t, getCh, contract.Queue, 5*time.Second)
	if string(msg.Body) != string(body) {
		t.Fatalf("body = %q, want %q", msg.Body, body)
	}
	if got, _ := msg.Headers[contract.HeaderEventType].(string); got != contract.EventType {
		t.Errorf("event_type header = %v, want %q", msg.Headers[contract.HeaderEventType], contract.EventType)
	}
	traceparent, _ := msg.Headers[contract.HeaderTraceparent].(string)
	if traceparent == "" {
		t.Fatalf("traceparent header = %v, want non-empty", msg.Headers[contract.HeaderTraceparent])
	}
	carrier := propagation.MapCarrier{contract.HeaderTraceparent: traceparent}
	deliveredSpanContext := trace.SpanContextFromContext(propagation.TraceContext{}.Extract(context.Background(), carrier))
	if !deliveredSpanContext.IsValid() {
		t.Fatalf("traceparent header %q did not extract to a valid span context", traceparent)
	}
	if got := deliveredSpanContext.TraceID(); got != traceID {
		t.Errorf("traceparent trace id = %s, want %s", got, traceID)
	}
	if got, _ := msg.Headers[contract.HeaderCorrelationID].(string); got != cid {
		t.Errorf("correlation_id header = %v, want %q", msg.Headers[contract.HeaderCorrelationID], cid)
	}
}

func getWithin(t *testing.T, ch *amqp.Channel, queue string, timeout time.Duration) amqp.Delivery {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		msg, ok, err := ch.Get(queue, true)
		if err != nil {
			t.Fatalf("get from %q: %v", queue, err)
		}
		if ok {
			return msg
		}
		if time.Now().After(deadline) {
			t.Fatalf("no message in %q within %s", queue, timeout)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
