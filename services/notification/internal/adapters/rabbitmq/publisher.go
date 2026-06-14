package rabbitmq

import (
	"context"
	"fmt"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/notification/internal/app"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel/propagation"
)

type Publisher struct{ conn *amqp.Connection }

func NewPublisher(conn *amqp.Connection) *Publisher { return &Publisher{conn: conn} }
func (p *Publisher) Publish(ctx context.Context, message app.OutboxMessage) error {
	ch, err := p.conn.Channel()
	if err != nil {
		return err
	}
	defer func() { _ = ch.Close() }()
	if err := ch.Confirm(false); err != nil {
		return err
	}
	headers := amqp.Table{contract.HeaderEventType: message.EventType}
	if message.CorrelationID != nil {
		headers[contract.HeaderCorrelationID] = *message.CorrelationID
	}
	propagation.TraceContext{}.Inject(ctx, headerCarrier(headers))
	confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx, message.Exchange, message.RoutingKey, false, false, amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: message.ID.String(), Headers: headers, Body: message.Payload})
	if err != nil {
		return err
	}
	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !acked {
		return fmt.Errorf("publish %s nacked", message.ID)
	}
	return nil
}
