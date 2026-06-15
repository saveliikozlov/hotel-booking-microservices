package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const consumerTracerName = "booking-service/rabbitmq"

type Coordinator interface {
	OnGuestsValidated(context.Context, contract.GuestsValidated) error
	OnGuestValidationFailed(context.Context, contract.GuestValidationFailed) error
	OnRoomReserved(context.Context, contract.RoomReserved) error
	OnRoomReservationFailed(context.Context, contract.RoomReservationFailed) error
	OnRoomReleased(context.Context, contract.RoomReleased) error
	OnNotificationSent(context.Context, contract.NotificationSent) error
}

type Consumer struct {
	conn        *amqp.Connection
	coordinator Coordinator
	maxRetries  int
	logger      *slog.Logger
}

func NewConsumer(conn *amqp.Connection, coordinator Coordinator, maxRetries int, logger *slog.Logger) *Consumer {
	if maxRetries < 1 {
		maxRetries = contract.MaxRetries
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Consumer{conn: conn, coordinator: coordinator, maxRetries: maxRetries, logger: logger}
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
	deliveries, err := ch.Consume(contract.BookingRepliesQueue, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %q: %w", contract.BookingRepliesQueue, err)
	}
	c.logger.InfoContext(ctx, "booking reply consumer started", "queue", contract.BookingRepliesQueue)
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
	deliveryCtx := withCorrelation(ctx, delivery)
	deliveryCtx = propagation.TraceContext{}.Extract(deliveryCtx, headerCarrier(delivery.Headers))
	eventType := headerString(delivery.Headers, contract.HeaderEventType)
	deliveryCtx, span := otel.Tracer(consumerTracerName).Start(deliveryCtx, "rabbitmq consume "+eventType,
		trace.WithSpanKind(trace.SpanKindConsumer))
	defer span.End()

	lastErr := errors.New("booking reply processing failed before any attempt")
	for attempt := 1; attempt <= c.maxRetries; attempt++ {
		err := dispatch(deliveryCtx, c.coordinator, eventType, delivery.Body)
		if err == nil {
			if ackErr := delivery.Ack(false); ackErr != nil {
				return fmt.Errorf("ack delivery %d: %w", delivery.DeliveryTag, ackErr)
			}
			return nil
		}
		lastErr = err
		c.logger.WarnContext(deliveryCtx, "booking reply processing failed", "event_type", eventType, "attempt", attempt, "error", err)
	}
	span.RecordError(lastErr)
	span.SetStatus(codes.Error, lastErr.Error())
	if nackErr := delivery.Nack(false, false); nackErr != nil {
		return fmt.Errorf("nack delivery %d: %w", delivery.DeliveryTag, nackErr)
	}
	c.logger.ErrorContext(deliveryCtx, "booking reply dead-lettered", "event_type", eventType, "error", lastErr)
	return nil
}

func dispatch(ctx context.Context, coordinator Coordinator, eventType string, body []byte) error {
	switch eventType {
	case contract.EventGuestsValidated:
		var ev contract.GuestsValidated
		if err := json.Unmarshal(body, &ev); err != nil {
			return err
		}
		return coordinator.OnGuestsValidated(ctx, ev)
	case contract.EventGuestValidationFailed:
		var ev contract.GuestValidationFailed
		if err := json.Unmarshal(body, &ev); err != nil {
			return err
		}
		return coordinator.OnGuestValidationFailed(ctx, ev)
	case contract.EventRoomReserved:
		var ev contract.RoomReserved
		if err := json.Unmarshal(body, &ev); err != nil {
			return err
		}
		return coordinator.OnRoomReserved(ctx, ev)
	case contract.EventRoomReservationFailed:
		var ev contract.RoomReservationFailed
		if err := json.Unmarshal(body, &ev); err != nil {
			return err
		}
		return coordinator.OnRoomReservationFailed(ctx, ev)
	case contract.EventRoomReleased:
		var ev contract.RoomReleased
		if err := json.Unmarshal(body, &ev); err != nil {
			return err
		}
		return coordinator.OnRoomReleased(ctx, ev)
	case contract.EventNotificationSent:
		var ev contract.NotificationSent
		if err := json.Unmarshal(body, &ev); err != nil {
			return err
		}
		return coordinator.OnNotificationSent(ctx, ev)
	default:
		return fmt.Errorf("unsupported saga event type %q", eventType)
	}
}
