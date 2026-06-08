package rabbitmq

import (
	"context"
	"fmt"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/booking/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Publisher publishes outbox messages to the contract exchange using a
// confirm-mode channel, so Publish returns only after the broker acks.
type Publisher struct {
	conn *amqp.Connection
}

// NewPublisher wraps an established AMQP connection. The connection lifecycle
// (dial/close) is owned by the caller.
func NewPublisher(conn *amqp.Connection) *Publisher {
	return &Publisher{conn: conn}
}

// Publish opens a confirm-mode channel, publishes the message to the contract
// exchange/routing-key, and waits for the broker confirmation. A fresh channel
// per call keeps the adapter robust against transient channel errors at the low
// volumes this outbox produces.
func (p *Publisher) Publish(ctx context.Context, msg app.OutboxMessage) error {
	ch, err := p.conn.Channel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Confirm(false); err != nil {
		return fmt.Errorf("enable publisher confirms: %w", err)
	}

	confirmation, err := ch.PublishWithDeferredConfirmWithContext(
		ctx, contract.Exchange, contract.RoutingKey, false, false, buildPublishing(msg))
	if err != nil {
		return fmt.Errorf("publish %s: %w", msg.ID, err)
	}

	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("await confirm %s: %w", msg.ID, err)
	}
	if !acked {
		return fmt.Errorf("publish %s nacked by broker", msg.ID)
	}
	return nil
}

func buildPublishing(msg app.OutboxMessage) amqp.Publishing {
	headers := amqp.Table{contract.HeaderEventType: msg.EventType}
	if msg.Traceparent != nil {
		headers[contract.HeaderTraceparent] = *msg.Traceparent
	}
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
