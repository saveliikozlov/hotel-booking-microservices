package topology

import (
	"fmt"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	amqp "github.com/rabbitmq/amqp091-go"
)

func Declare(ch *amqp.Channel) error {
	if err := ch.ExchangeDeclare(contract.Exchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange %q: %w", contract.Exchange, err)
	}
	if err := ch.ExchangeDeclare(contract.DeadLetterExchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead-letter exchange %q: %w", contract.DeadLetterExchange, err)
	}

	if _, err := ch.QueueDeclare(contract.DeadLetterQueue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead-letter queue %q: %w", contract.DeadLetterQueue, err)
	}
	if err := ch.QueueBind(contract.DeadLetterQueue, contract.RoutingKey, contract.DeadLetterExchange, false, nil); err != nil {
		return fmt.Errorf("bind dead-letter queue %q: %w", contract.DeadLetterQueue, err)
	}

	queueArgs := amqp.Table{
		"x-dead-letter-exchange":    contract.DeadLetterExchange,
		"x-dead-letter-routing-key": contract.RoutingKey,
	}
	if _, err := ch.QueueDeclare(contract.Queue, true, false, false, false, queueArgs); err != nil {
		return fmt.Errorf("declare queue %q: %w", contract.Queue, err)
	}
	if err := ch.QueueBind(contract.Queue, contract.RoutingKey, contract.Exchange, false, nil); err != nil {
		return fmt.Errorf("bind queue %q: %w", contract.Queue, err)
	}

	if err := ch.ExchangeDeclare(contract.SagaExchange, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange %q: %w", contract.SagaExchange, err)
	}

	type sagaQueue struct {
		name     string
		dlq      string
		bindings []string
	}
	queues := []sagaQueue{
		{contract.GuestCommandsQueue, contract.GuestCommandsDLQ, []string{contract.EventValidateGuests}},
		{contract.HotelCommandsQueue, contract.HotelCommandsDLQ, []string{contract.EventReserveRoom, contract.EventReleaseRoom}},
		{contract.NotificationCommandsQueue, contract.NotificationCommandsDLQ, []string{contract.EventBookingConfirmed}},
		{contract.BookingRepliesQueue, contract.BookingRepliesDLQ, []string{
			contract.EventGuestsValidated, contract.EventGuestValidationFailed,
			contract.EventRoomReserved, contract.EventRoomReservationFailed,
			contract.EventRoomReleased, contract.EventNotificationSent, contract.EventNotificationFailed,
		}},
	}
	for _, q := range queues {
		if _, err := ch.QueueDeclare(q.dlq, true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare dlq %q: %w", q.dlq, err)
		}
		if err := ch.QueueBind(q.dlq, q.name, contract.DeadLetterExchange, false, nil); err != nil {
			return fmt.Errorf("bind dlq %q: %w", q.dlq, err)
		}
		args := amqp.Table{
			"x-dead-letter-exchange":    contract.DeadLetterExchange,
			"x-dead-letter-routing-key": q.name,
		}
		if _, err := ch.QueueDeclare(q.name, true, false, false, false, args); err != nil {
			return fmt.Errorf("declare queue %q: %w", q.name, err)
		}
		for _, rk := range q.bindings {
			if err := ch.QueueBind(q.name, rk, contract.SagaExchange, false, nil); err != nil {
				return fmt.Errorf("bind queue %q rk %q: %w", q.name, rk, err)
			}
		}
	}

	return nil
}
