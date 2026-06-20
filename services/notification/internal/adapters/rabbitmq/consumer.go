package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "notification-service/rabbitmq"

type Handler interface {
	Handle(context.Context, contract.BookingConfirmed) error
}

type HandlerFunc func(context.Context, contract.BookingConfirmed) error

func (f HandlerFunc) Handle(ctx context.Context, event contract.BookingConfirmed) error {
	return f(ctx, event)
}

type Consumer struct {
	conn       *amqp.Connection
	handler    Handler
	maxRetries int
	logger     *slog.Logger
	metrics    Recorder
}

func NewConsumer(conn *amqp.Connection, handler Handler, maxRetries int, logger *slog.Logger, recorders ...Recorder) *Consumer {
	if maxRetries < 1 {
		maxRetries = contract.MaxRetries
	}
	if logger == nil {
		logger = slog.Default()
	}
	metrics := Recorder(NoopRecorder{})
	if len(recorders) > 0 && recorders[0] != nil {
		metrics = recorders[0]
	}
	return &Consumer{
		conn:       conn,
		handler:    handler,
		maxRetries: maxRetries,
		logger:     logger,
		metrics:    metrics,
	}
}

func (c *Consumer) Start(ctx context.Context) error {
	ch, err := c.conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Qos(1, 0, false); err != nil {
		return fmt.Errorf("set qos: %w", err)
	}
	deliveries, err := ch.Consume(contract.NotificationCommandsQueue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %q: %w", contract.NotificationCommandsQueue, err)
	}

	c.logger.InfoContext(ctx, "notification consumer started", "queue", contract.NotificationCommandsQueue)
	for {
		select {
		case <-ctx.Done():
			return nil
		case delivery, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("delivery stream closed")
			}
			if err := c.processDelivery(ctx, delivery); err != nil {
				return err
			}
		}
	}
}

func (c *Consumer) processDelivery(ctx context.Context, delivery amqp.Delivery) error {
	startedAt := time.Now()
	deliveryCtx := withCorrelation(ctx, delivery)
	deliveryCtx = propagation.TraceContext{}.Extract(deliveryCtx, headerCarrier(delivery.Headers))
	deliveryCtx, span := otel.Tracer(tracerName).Start(deliveryCtx, "rabbitmq consume "+contract.EventBookingConfirmed,
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(consumeAttributes(delivery)...),
	)
	defer span.End()

	lastErr := errors.New("notification message processing failed before any retry attempt")
	for attempt := 1; attempt <= c.maxRetries; attempt++ {
		event, err := decodeDelivery(delivery)
		if err == nil {
			err = c.handler.Handle(deliveryCtx, event)
		}
		if err == nil {
			if ackErr := delivery.Ack(false); ackErr != nil {
				return fmt.Errorf("ack delivery %d: %w", delivery.DeliveryTag, ackErr)
			}
			c.metrics.AddConsumed(deliveryCtx, 1, StatusSuccess)
			c.metrics.RecordProcessingDuration(deliveryCtx, time.Since(startedAt))
			return nil
		}
		lastErr = err
		c.logger.WarnContext(deliveryCtx, "notification message processing failed",
			"queue", contract.NotificationCommandsQueue,
			"attempt", attempt,
			"maxRetries", c.maxRetries,
			"error", err,
		)
	}

	span.RecordError(lastErr)
	span.SetStatus(codes.Error, lastErr.Error())
	if nackErr := delivery.Nack(false, false); nackErr != nil {
		return fmt.Errorf("nack delivery %d: %w", delivery.DeliveryTag, nackErr)
	}
	c.metrics.AddConsumed(deliveryCtx, 1, StatusFailure)
	c.metrics.RecordProcessingDuration(deliveryCtx, time.Since(startedAt))
	c.metrics.AddDeadLettered(deliveryCtx, 1)
	c.logger.ErrorContext(deliveryCtx, "notification message dead-lettered",
		"queue", contract.NotificationCommandsQueue,
		"error", lastErr,
	)
	return nil
}

func consumeAttributes(delivery amqp.Delivery) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String("messaging.system", "rabbitmq"),
		attribute.String("messaging.destination.name", contract.NotificationCommandsQueue),
		attribute.String("messaging.operation", "process"),
		attribute.String("messaging.message.id", delivery.MessageId),
	}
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

func (c headerCarrier) Set(key, value string) { c[key] = value }

func (c headerCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for key := range c {
		keys = append(keys, key)
	}
	return keys
}

func decodeDelivery(delivery amqp.Delivery) (contract.BookingConfirmed, error) {
	eventType := headerString(delivery.Headers, contract.HeaderEventType)
	if eventType != contract.EventBookingConfirmed {
		return contract.BookingConfirmed{}, fmt.Errorf("unexpected event_type %q", eventType)
	}
	var event contract.BookingConfirmed
	if err := json.Unmarshal(delivery.Body, &event); err != nil {
		return contract.BookingConfirmed{}, fmt.Errorf("decode booking event: %w", err)
	}
	return event, nil
}

func withCorrelation(ctx context.Context, delivery amqp.Delivery) context.Context {
	id := headerString(delivery.Headers, contract.HeaderCorrelationID)
	if id == "" {
		id = delivery.CorrelationId
	}
	if id == "" {
		return ctx
	}
	return correlation.WithID(ctx, id)
}

func headerString(headers amqp.Table, key string) string {
	if headers == nil {
		return ""
	}
	switch value := headers[key].(type) {
	case string:
		return value
	case []byte:
		return string(value)
	case fmt.Stringer:
		return value.String()
	default:
		return ""
	}
}
