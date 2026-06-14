package rabbitmq

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel/propagation"
)

type Publisher struct{ conn *amqp.Connection }

func NewPublisher(conn *amqp.Connection) *Publisher { return &Publisher{conn: conn} }
func (p *Publisher) PublishNotificationSent(ctx context.Context, bookingID string) error {
	ch, err := p.conn.Channel()
	if err != nil {
		return err
	}
	defer func() { _ = ch.Close() }()
	if err := ch.Confirm(false); err != nil {
		return err
	}
	headers := amqp.Table{contract.HeaderEventType: contract.EventNotificationSent}
	if correlationID := correlation.IDFromContext(ctx); correlationID != "" {
		headers[contract.HeaderCorrelationID] = correlationID
	}
	propagation.TraceContext{}.Inject(ctx, headerCarrier(headers))
	payload, err := json.Marshal(contract.NotificationSent{BookingID: bookingID})
	if err != nil {
		return err
	}
	confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx, contract.SagaExchange, contract.EventNotificationSent, false, false, amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: uuid.NewString(), Headers: headers, Body: payload})
	if err != nil {
		return err
	}
	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !acked {
		return fmt.Errorf("publish NotificationSent for %s nacked", bookingID)
	}
	return nil
}
