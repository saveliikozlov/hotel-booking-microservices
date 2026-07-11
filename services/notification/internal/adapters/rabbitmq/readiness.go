package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/health"
	amqp "github.com/rabbitmq/amqp091-go"
)

// NewReadinessChecker verifies that RabbitMQ accepts channel operations without
// publishing, consuming, or otherwise changing broker state.
func NewReadinessChecker(conn *amqp.Connection) health.Checker {
	return &readinessChecker{
		isClosed: conn.IsClosed,
		openChannel: func() (io.Closer, error) {
			return conn.Channel()
		},
	}
}

type readinessChecker struct {
	isClosed    func() bool
	openChannel func() (io.Closer, error)
}

func (c *readinessChecker) Check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.isClosed() {
		return errors.New("rabbitmq connection is closed")
	}
	channel, err := c.openChannel()
	if err != nil {
		return fmt.Errorf("open RabbitMQ readiness channel: %w", err)
	}
	if err := channel.Close(); err != nil {
		return fmt.Errorf("close RabbitMQ readiness channel: %w", err)
	}
	return ctx.Err()
}
