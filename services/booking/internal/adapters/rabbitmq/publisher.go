package rabbitmq

import (
	"context"
	"fmt"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "booking-service/rabbitmq"

// Publisher publishes outbox messages to the contract exchange using a
// confirm-mode channel, so Publish returns only after the broker acks.
type Publisher struct {
	conn channelProvider
}

// NewPublisher wraps an established AMQP connection. The connection lifecycle
// (dial/close) is owned by the caller. Passing a *Connection makes the
// publisher resilient to broker drops; a raw *amqp.Connection also satisfies
// channelProvider for tests.
func NewPublisher(conn channelProvider) *Publisher {
	return &Publisher{conn: conn}
}

// Publish opens a confirm-mode channel, publishes the message to the contract
// exchange/routing-key, and waits for the broker confirmation. A fresh channel
// per call keeps the adapter robust against transient channel errors at the low
// volumes this outbox produces.
func (p *Publisher) Publish(ctx context.Context, msg app.OutboxMessage) error {
	ctx, span := otel.Tracer(tracerName).Start(ctx, "rabbitmq publish "+msg.EventType,
		trace.WithSpanKind(trace.SpanKindProducer),
		trace.WithAttributes(publishAttributes(msg)...),
	)
	defer span.End()

	ch, err := p.conn.Channel()
	if err != nil {
		recordSpanError(span, err)
		return fmt.Errorf("open channel: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Confirm(false); err != nil {
		recordSpanError(span, err)
		return fmt.Errorf("enable publisher confirms: %w", err)
	}

	confirmation, err := ch.PublishWithDeferredConfirmWithContext(
		ctx, msg.Exchange, msg.RoutingKey, false, false, buildPublishing(ctx, msg))
	if err != nil {
		recordSpanError(span, err)
		return fmt.Errorf("publish %s: %w", msg.ID, err)
	}

	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		recordSpanError(span, err)
		return fmt.Errorf("await confirm %s: %w", msg.ID, err)
	}
	if !acked {
		err := fmt.Errorf("publish %s nacked by broker", msg.ID)
		recordSpanError(span, err)
		return err
	}
	return nil
}

func buildPublishing(ctx context.Context, msg app.OutboxMessage) amqp.Publishing {
	headers := amqp.Table{contract.HeaderEventType: msg.EventType}
	propagation.TraceContext{}.Inject(ctx, headerCarrier(headers))
	if msg.CorrelationID != nil {
		headers[contract.HeaderCorrelationID] = *msg.CorrelationID
	}
	return amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    msg.ID.String(),
		Headers:      headers,
		Body:         msg.Payload,
	}
}

func publishAttributes(msg app.OutboxMessage) []attribute.KeyValue {
	attrs := []attribute.KeyValue{
		attribute.String("messaging.system", "rabbitmq"),
		attribute.String("messaging.destination.name", msg.Exchange),
		attribute.String("messaging.rabbitmq.routing_key", msg.RoutingKey),
		attribute.String("messaging.message.id", msg.ID.String()),
		attribute.String("messaging.operation", "publish"),
	}
	if msg.CorrelationID != nil {
		attrs = append(attrs, attribute.String("messaging.message.conversation_id", *msg.CorrelationID))
	}
	return attrs
}

func recordSpanError(span trace.Span, err error) {
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
}

type headerCarrier amqp.Table

func (c headerCarrier) Get(key string) string {
	switch v := c[key].(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return ""
	}
}

func (c headerCarrier) Set(key, value string) {
	c[key] = value
}

func (c headerCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for key := range c {
		keys = append(keys, key)
	}
	return keys
}
