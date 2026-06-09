package rabbitmq

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestProcessDeliveryAcksAfterSuccessfulProcessing(t *testing.T) {
	acks := &recordingAcknowledger{}
	metrics := &recordingMetrics{}
	var handled int
	consumer := NewConsumer(nil, HandlerFunc(func(ctx context.Context, event contract.BookingCreated) error {
		handled++
		if event.BookingID != "booking-1" {
			t.Errorf("BookingID = %q, want booking-1", event.BookingID)
		}
		if got := correlation.IDFromContext(ctx); got != "corr-123" {
			t.Errorf("correlation id = %q, want corr-123", got)
		}
		return nil
	}), 3, slog.New(slog.NewTextHandler(io.Discard, nil)), metrics)

	err := consumer.processDelivery(context.Background(), amqp.Delivery{
		Acknowledger: acks,
		DeliveryTag:  42,
		Headers: amqp.Table{
			contract.HeaderEventType:     contract.EventType,
			contract.HeaderCorrelationID: "corr-123",
		},
		Body: []byte(`{
			"bookingId":"booking-1",
			"roomId":"room-1",
			"guestIds":["guest-1"],
			"checkInDate":"2065-01-01",
			"checkOutDate":"2065-01-02",
			"status":"Pending",
			"totalPriceCents":10000,
			"createdAt":"2026-06-04T12:32:32Z"
		}`),
	})
	if err != nil {
		t.Fatalf("processDelivery: %v", err)
	}
	if handled != 1 {
		t.Errorf("handler calls = %d, want 1", handled)
	}
	if acks.ackTag != 42 || acks.ackMultiple {
		t.Errorf("ack = tag %d multiple %t, want tag 42 multiple false", acks.ackTag, acks.ackMultiple)
	}
	if acks.nackCalls != 0 {
		t.Errorf("nack calls = %d, want 0", acks.nackCalls)
	}
	if metrics.consumed != 1 {
		t.Errorf("consumed metric = %d, want 1", metrics.consumed)
	}
	if metrics.deadLettered != 0 {
		t.Errorf("dead-lettered metric = %d, want 0", metrics.deadLettered)
	}
	if got := metrics.durationResult(0); got != ResultSuccess {
		t.Errorf("duration result = %q, want %q", got, ResultSuccess)
	}
}

func TestProcessDeliveryRetriesThenNacksWithoutRequeue(t *testing.T) {
	acks := &recordingAcknowledger{}
	metrics := &recordingMetrics{}
	var handled int
	consumer := NewConsumer(nil, HandlerFunc(func(context.Context, contract.BookingCreated) error {
		handled++
		return errors.New("temporary notification failure")
	}), 3, slog.New(slog.NewTextHandler(io.Discard, nil)), metrics)

	err := consumer.processDelivery(context.Background(), amqp.Delivery{
		Acknowledger: acks,
		DeliveryTag:  77,
		Headers: amqp.Table{
			contract.HeaderEventType: contract.EventType,
		},
		Body: []byte(`{
			"bookingId":"booking-1",
			"roomId":"room-1",
			"status":"Pending",
			"createdAt":"2026-06-04T12:32:32Z"
		}`),
	})
	if err != nil {
		t.Fatalf("processDelivery: %v", err)
	}
	if handled != 3 {
		t.Errorf("handler calls = %d, want 3", handled)
	}
	if acks.ackCalls != 0 {
		t.Errorf("ack calls = %d, want 0", acks.ackCalls)
	}
	if acks.nackTag != 77 || acks.nackMultiple || acks.nackRequeue {
		t.Errorf("nack = tag %d multiple %t requeue %t, want tag 77 multiple false requeue false",
			acks.nackTag, acks.nackMultiple, acks.nackRequeue)
	}
	if metrics.consumed != 0 {
		t.Errorf("consumed metric = %d, want 0", metrics.consumed)
	}
	if metrics.deadLettered != 1 {
		t.Errorf("dead-lettered metric = %d, want 1", metrics.deadLettered)
	}
	if got := metrics.durationResult(0); got != ResultDeadLettered {
		t.Errorf("duration result = %q, want %q", got, ResultDeadLettered)
	}
}

func TestProcessDeliveryNacksMalformedMessageWithoutCallingHandler(t *testing.T) {
	acks := &recordingAcknowledger{}
	consumer := NewConsumer(nil, HandlerFunc(func(context.Context, contract.BookingCreated) error {
		t.Fatal("handler should not be called for malformed JSON")
		return nil
	}), 2, slog.New(slog.NewTextHandler(io.Discard, nil)))

	err := consumer.processDelivery(context.Background(), amqp.Delivery{
		Acknowledger: acks,
		DeliveryTag:  99,
		Headers: amqp.Table{
			contract.HeaderEventType: contract.EventType,
		},
		Body: []byte(`{`),
	})
	if err != nil {
		t.Fatalf("processDelivery: %v", err)
	}
	if acks.ackCalls != 0 {
		t.Errorf("ack calls = %d, want 0", acks.ackCalls)
	}
	if acks.nackTag != 99 || acks.nackRequeue {
		t.Errorf("nack = tag %d requeue %t, want tag 99 requeue false", acks.nackTag, acks.nackRequeue)
	}
}

type recordingAcknowledger struct {
	ackCalls    int
	ackTag      uint64
	ackMultiple bool

	nackCalls    int
	nackTag      uint64
	nackMultiple bool
	nackRequeue  bool
}

func (r *recordingAcknowledger) Ack(tag uint64, multiple bool) error {
	r.ackCalls++
	r.ackTag = tag
	r.ackMultiple = multiple
	return nil
}

func (r *recordingAcknowledger) Nack(tag uint64, multiple, requeue bool) error {
	r.nackCalls++
	r.nackTag = tag
	r.nackMultiple = multiple
	r.nackRequeue = requeue
	return nil
}

func (r *recordingAcknowledger) Reject(uint64, bool) error {
	return nil
}

type recordingMetrics struct {
	consumed     int64
	deadLettered int64
	durations    []recordedDuration
}

type recordedDuration struct {
	duration time.Duration
	result   string
}

func (r *recordingMetrics) AddConsumed(context.Context, int64) {
	r.consumed++
}

func (r *recordingMetrics) RecordProcessingDuration(_ context.Context, duration time.Duration, result string) {
	r.durations = append(r.durations, recordedDuration{
		duration: duration,
		result:   result,
	})
}

func (r *recordingMetrics) AddDeadLettered(context.Context, int64) {
	r.deadLettered++
}

func (r *recordingMetrics) durationResult(index int) string {
	if len(r.durations) <= index {
		return ""
	}
	return r.durations[index].result
}

func TestProcessDeliveryContinuesTraceFromHeaders(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	const traceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	consumer := NewConsumer(nil, HandlerFunc(func(context.Context, contract.BookingCreated) error {
		return nil
	}), 3, slog.New(slog.NewTextHandler(io.Discard, nil)))

	err := consumer.processDelivery(context.Background(), amqp.Delivery{
		Acknowledger: &recordingAcknowledger{},
		DeliveryTag:  7,
		MessageId:    "msg-1",
		Headers: amqp.Table{
			contract.HeaderEventType:   contract.EventType,
			contract.HeaderTraceparent: traceparent,
		},
		Body: []byte(`{"bookingId":"b","roomId":"r","status":"Pending","createdAt":"2026-06-04T12:32:32Z"}`),
	})
	if err != nil {
		t.Fatalf("processDelivery: %v", err)
	}

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("recorded spans = %d, want 1", len(spans))
	}
	span := spans[0]
	if span.SpanKind() != trace.SpanKindConsumer {
		t.Errorf("span kind = %v, want Consumer", span.SpanKind())
	}
	if got := span.SpanContext().TraceID().String(); got != "0af7651916cd43dd8448eb211c80319c" {
		t.Errorf("trace ID = %s, want continuation of publisher trace", got)
	}
	if got := span.Parent().SpanID().String(); got != "b7ad6b7169203331" {
		t.Errorf("parent span ID = %s, want b7ad6b7169203331", got)
	}
}
