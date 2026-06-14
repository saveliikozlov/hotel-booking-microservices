package rabbitmq

import (
	"context"
	"fmt"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"

	amqp "github.com/rabbitmq/amqp091-go"
)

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
