package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel/propagation"
)

type SagaHandler interface {
	OnReserveRoom(ctx context.Context, messageID uuid.UUID, event contract.ReserveRoom) error
	OnReleaseRoom(ctx context.Context, messageID uuid.UUID, event contract.ReleaseRoom) error
}

type Consumer struct {
	conn       *amqp.Connection
	handler    SagaHandler
	maxRetries int
	logger     *slog.Logger
}

func NewConsumer(conn *amqp.Connection, handler SagaHandler, maxRetries int, logger *slog.Logger) *Consumer {
	if maxRetries < 1 {
		maxRetries = contract.MaxRetries
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Consumer{conn: conn, handler: handler, maxRetries: maxRetries, logger: logger}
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
	deliveries, err := ch.Consume(contract.HotelCommandsQueue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("delivery stream closed")
			}
			if err := c.process(ctx, delivery); err != nil {
				return err
			}
		}
	}
}

func (c *Consumer) process(ctx context.Context, delivery amqp.Delivery) error {
	ctx = withMessageContext(ctx, delivery)
	eventType := headerString(delivery.Headers, contract.HeaderEventType)
	messageID, err := uuid.Parse(delivery.MessageId)
	if err != nil {
		c.logger.ErrorContext(ctx, "hotel saga command missing message id", "event_type", eventType, "error", err)
		return delivery.Nack(false, false)
	}
	var lastErr error
	for attempt := 1; attempt <= c.maxRetries; attempt++ {
		if err := dispatch(ctx, c.handler, messageID, eventType, delivery.Body); err == nil {
			return delivery.Ack(false)
		} else {
			lastErr = err
			c.logger.WarnContext(ctx, "hotel saga command failed", "event_type", eventType, "attempt", attempt, "error", err)
		}
	}
	if err := delivery.Nack(false, false); err != nil {
		return err
	}
	c.logger.ErrorContext(ctx, "hotel saga command dead-lettered", "event_type", eventType, "error", lastErr)
	return nil
}

func dispatch(ctx context.Context, handler SagaHandler, messageID uuid.UUID, eventType string, body []byte) error {
	switch eventType {
	case contract.EventReserveRoom:
		var event contract.ReserveRoom
		if err := json.Unmarshal(body, &event); err != nil {
			return fmt.Errorf("decode ReserveRoom: %w", err)
		}
		return handler.OnReserveRoom(ctx, messageID, event)
	case contract.EventReleaseRoom:
		var event contract.ReleaseRoom
		if err := json.Unmarshal(body, &event); err != nil {
			return fmt.Errorf("decode ReleaseRoom: %w", err)
		}
		return handler.OnReleaseRoom(ctx, messageID, event)
	default:
		return fmt.Errorf("unsupported saga event type %q", eventType)
	}
}

func withMessageContext(ctx context.Context, delivery amqp.Delivery) context.Context {
	if id := headerString(delivery.Headers, contract.HeaderCorrelationID); id != "" {
		ctx = correlation.WithID(ctx, id)
	}
	return propagation.TraceContext{}.Extract(ctx, headerCarrier(delivery.Headers))
}

type headerCarrier amqp.Table

func (c headerCarrier) Get(key string) string { return headerString(amqp.Table(c), key) }
func (c headerCarrier) Set(key, value string) { c[key] = value }
func (c headerCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for key := range c {
		keys = append(keys, key)
	}
	return keys
}
func headerString(headers amqp.Table, key string) string {
	switch value := headers[key].(type) {
	case string:
		return value
	case []byte:
		return string(value)
	default:
		return ""
	}
}
