package rabbitmq

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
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
	consumer := NewConsumer(nil, HandlerFunc(func(ctx context.Context, event contract.BookingConfirmed) error {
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
			contract.HeaderEventType:     contract.EventBookingConfirmed,
			contract.HeaderCorrelationID: "corr-123",
		},
		Body: []byte(`{
			"bookingId":"booking-1",
			"roomId":"room-1",
			"guestIds":["guest-1"],
			"checkInDate":"2065-01-01",
			"checkOutDate":"2065-01-02",
			"totalPriceCents":10000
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
	if metrics.consumedStatus != StatusSuccess {
		t.Errorf("consumed status = %q, want %q", metrics.consumedStatus, StatusSuccess)
	}
	if metrics.deadLettered != 0 {
		t.Errorf("dead-lettered metric = %d, want 0", metrics.deadLettered)
	}
	if len(metrics.durations) != 1 {
		t.Errorf("duration count = %d, want 1", len(metrics.durations))
	}
}

func TestProcessDeliveryRetriesThenNacksWithoutRequeue(t *testing.T) {
	acks := &recordingAcknowledger{}
	metrics := &recordingMetrics{}
	var handled int
	consumer := NewConsumer(nil, HandlerFunc(func(context.Context, contract.BookingConfirmed) error {
		handled++
		return errors.New("temporary notification failure")
	}), 3, slog.New(slog.NewTextHandler(io.Discard, nil)), metrics)

	err := consumer.processDelivery(context.Background(), amqp.Delivery{
		Acknowledger: acks,
		DeliveryTag:  77,
		Headers: amqp.Table{
			contract.HeaderEventType: contract.EventBookingConfirmed,
		},
		Body: []byte(`{
			"bookingId":"booking-1",
			"roomId":"room-1",
			"totalPriceCents":10000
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
	if metrics.consumed != 1 {
		t.Errorf("consumed metric = %d, want 1", metrics.consumed)
	}
	if metrics.consumedStatus != StatusFailure {
		t.Errorf("consumed status = %q, want %q", metrics.consumedStatus, StatusFailure)
	}
	if metrics.deadLettered != 1 {
		t.Errorf("dead-lettered metric = %d, want 1", metrics.deadLettered)
	}
	if len(metrics.durations) != 1 {
		t.Errorf("duration count = %d, want 1", len(metrics.durations))
	}
}

func TestProcessDeliveryNacksMalformedMessageWithoutCallingHandler(t *testing.T) {
	acks := &recordingAcknowledger{}
	consumer := NewConsumer(nil, HandlerFunc(func(context.Context, contract.BookingConfirmed) error {
		t.Fatal("handler should not be called for malformed JSON")
		return nil
	}), 2, slog.New(slog.NewTextHandler(io.Discard, nil)))

	err := consumer.processDelivery(context.Background(), amqp.Delivery{
		Acknowledger: acks,
		DeliveryTag:  99,
		Headers: amqp.Table{
			contract.HeaderEventType: contract.EventBookingConfirmed,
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
	consumed       int64
	consumedStatus string
	deadLettered   int64
	durations      []time.Duration
}

func (r *recordingMetrics) AddConsumed(_ context.Context, n int64, status string) {
	r.consumed += n
	r.consumedStatus = status
}

func (r *recordingMetrics) RecordProcessingDuration(_ context.Context, duration time.Duration) {
	r.durations = append(r.durations, duration)
}

func (r *recordingMetrics) AddDeadLettered(_ context.Context, n int64) {
	r.deadLettered += n
}

func TestProcessDeliveryContinuesTraceFromHeaders(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })

	const traceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	consumer := NewConsumer(nil, HandlerFunc(func(context.Context, contract.BookingConfirmed) error {
		return nil
	}), 3, slog.New(slog.NewTextHandler(io.Discard, nil)))

	err := consumer.processDelivery(context.Background(), amqp.Delivery{
		Acknowledger: &recordingAcknowledger{},
		DeliveryTag:  7,
		MessageId:    "msg-1",
		Headers: amqp.Table{
			contract.HeaderEventType:   contract.EventBookingConfirmed,
			contract.HeaderTraceparent: traceparent,
		},
		Body: []byte(`{"bookingId":"b","roomId":"r","totalPriceCents":10000}`),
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

func TestConsumerCancelsThenAcksInFlightDeliveryBeforeClosing(t *testing.T) {
	events := &orderedEvents{}
	channel := newDrainChannel(events)
	handling := make(chan struct{})
	finish := make(chan struct{})
	consumer := NewConsumer(nil, HandlerFunc(func(ctx context.Context, _ contract.BookingConfirmed) error {
		close(handling)
		<-finish
		return ctx.Err()
	}), 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	consumer.openChannel = func() (deliveryChannel, error) { return channel, nil }

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- consumer.Start(ctx) }()

	channel.deliveries <- drainDelivery(&orderedAcknowledger{events: events})
	waitForSignal(t, handling)
	cancel()
	waitForSignal(t, channel.cancelled)
	assertEvents(t, events, "cancel")

	close(finish)
	if err := waitForResult(t, result); err != nil {
		t.Fatalf("Start: %v", err)
	}
	assertEvents(t, events, "cancel", "ack", "close")
	if channel.consumerTag != notificationConsumerTag {
		t.Errorf("consumer tag = %q, want %q", channel.consumerTag, notificationConsumerTag)
	}
	if channel.prefetchCount != 1 {
		t.Errorf("prefetch count = %d, want 1", channel.prefetchCount)
	}
}

func TestConsumerWaitsForCancellationBeforeAcknowledging(t *testing.T) {
	events := &orderedEvents{}
	channel := newDrainChannel(events)
	cancelRelease := make(chan struct{})
	channel.cancelRelease = cancelRelease
	handling := make(chan struct{})
	finish := make(chan struct{})
	consumer := NewConsumer(nil, HandlerFunc(func(context.Context, contract.BookingConfirmed) error {
		close(handling)
		<-finish
		return nil
	}), 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	consumer.openChannel = func() (deliveryChannel, error) { return channel, nil }

	acknowledger := &orderedAcknowledger{events: events, acked: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- consumer.Start(ctx) }()

	channel.deliveries <- drainDelivery(acknowledger)
	waitForSignal(t, handling)
	cancel()
	waitForSignal(t, channel.cancelStarted)
	close(finish)
	select {
	case <-acknowledger.acked:
		t.Fatal("delivery acknowledged before consumer cancellation completed")
	case <-time.After(20 * time.Millisecond):
	}

	close(cancelRelease)
	if err := waitForResult(t, result); err != nil {
		t.Fatalf("Start: %v", err)
	}
	assertEvents(t, events, "cancel", "ack", "close")
}

func TestConsumerIdleCancellationUsesDrainTimeout(t *testing.T) {
	events := &orderedEvents{}
	channel := newDrainChannel(events)
	cancelRelease := make(chan struct{})
	channel.cancelRelease = cancelRelease
	consumer := NewConsumer(nil, HandlerFunc(func(context.Context, contract.BookingConfirmed) error {
		t.Fatal("handler should not be called without a delivery")
		return nil
	}), 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	consumer.openChannel = func() (deliveryChannel, error) { return channel, nil }
	consumer.drainTimeout = 20 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- consumer.Start(ctx) }()
	cancel()
	waitForSignal(t, channel.cancelStarted)

	err := waitForResult(t, result)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Start error = %v, want context deadline exceeded", err)
	}
	assertEvents(t, events, "close")
	close(cancelRelease)
}

func TestConsumerDrainTimeoutClosesWithoutAcknowledging(t *testing.T) {
	events := &orderedEvents{}
	channel := newDrainChannel(events)
	handling := make(chan struct{})
	handlerStopped := make(chan struct{})
	consumer := NewConsumer(nil, HandlerFunc(func(ctx context.Context, _ contract.BookingConfirmed) error {
		close(handling)
		<-ctx.Done()
		close(handlerStopped)
		return ctx.Err()
	}), 1, slog.New(slog.NewTextHandler(io.Discard, nil)))
	consumer.openChannel = func() (deliveryChannel, error) { return channel, nil }
	consumer.drainTimeout = 20 * time.Millisecond

	acknowledger := &orderedAcknowledger{events: events}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() { result <- consumer.Start(ctx) }()

	channel.deliveries <- drainDelivery(acknowledger)
	waitForSignal(t, handling)
	cancel()
	err := waitForResult(t, result)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Start error = %v, want context deadline exceeded", err)
	}
	waitForSignal(t, handlerStopped)
	assertEvents(t, events, "cancel", "close")
	if acknowledger.ackCalls != 0 || acknowledger.nackCalls != 0 {
		t.Errorf("ack calls = %d, nack calls = %d, want both zero", acknowledger.ackCalls, acknowledger.nackCalls)
	}
}

type drainChannel struct {
	deliveries    chan amqp.Delivery
	events        *orderedEvents
	cancelStarted chan struct{}
	cancelled     chan struct{}
	cancelOnce    sync.Once
	cancelRelease <-chan struct{}
	consumerTag   string
	prefetchCount int
}

func newDrainChannel(events *orderedEvents) *drainChannel {
	return &drainChannel{
		deliveries:    make(chan amqp.Delivery, 1),
		events:        events,
		cancelStarted: make(chan struct{}),
		cancelled:     make(chan struct{}),
	}
}

func (c *drainChannel) Qos(prefetchCount, _ int, _ bool) error {
	c.prefetchCount = prefetchCount
	return nil
}

func (c *drainChannel) Consume(_ string, consumer string, _, _, _, _ bool, _ amqp.Table) (<-chan amqp.Delivery, error) {
	c.consumerTag = consumer
	return c.deliveries, nil
}

func (c *drainChannel) Cancel(_ string, _ bool) error {
	c.cancelOnce.Do(func() { close(c.cancelStarted) })
	if c.cancelRelease != nil {
		<-c.cancelRelease
	}
	c.events.add("cancel")
	close(c.cancelled)
	return nil
}

func (c *drainChannel) Close() error {
	c.events.add("close")
	return nil
}

type orderedAcknowledger struct {
	events    *orderedEvents
	acked     chan struct{}
	ackCalls  int
	nackCalls int
}

func (a *orderedAcknowledger) Ack(uint64, bool) error {
	a.ackCalls++
	a.events.add("ack")
	if a.acked != nil {
		close(a.acked)
	}
	return nil
}

func (a *orderedAcknowledger) Nack(uint64, bool, bool) error {
	a.nackCalls++
	a.events.add("nack")
	return nil
}

func (a *orderedAcknowledger) Reject(uint64, bool) error {
	return nil
}

type orderedEvents struct {
	mu     sync.Mutex
	values []string
}

func (e *orderedEvents) add(value string) {
	e.mu.Lock()
	e.values = append(e.values, value)
	e.mu.Unlock()
}

func (e *orderedEvents) snapshot() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.values...)
}

func drainDelivery(acknowledger amqp.Acknowledger) amqp.Delivery {
	return amqp.Delivery{
		Acknowledger: acknowledger,
		DeliveryTag:  1,
		Headers: amqp.Table{
			contract.HeaderEventType: contract.EventBookingConfirmed,
		},
		Body: []byte(`{"bookingId":"booking-1","roomId":"room-1","totalPriceCents":10000}`),
	}
}

func waitForSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for signal")
	}
}

func waitForResult(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for result")
		return nil
	}
}

func assertEvents(t *testing.T, events *orderedEvents, want ...string) {
	t.Helper()
	got := events.snapshot()
	if len(got) != len(want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("events = %v, want %v", got, want)
		}
	}
}
