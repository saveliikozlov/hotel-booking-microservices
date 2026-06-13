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

	return nil
}
