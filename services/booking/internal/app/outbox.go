package app

import (
	"context"

	"github.com/google/uuid"
)

// OutboxMessage is one unpublished row from the booking outbox, as handed to
// the publisher by the outbox worker.
type OutboxMessage struct {
	ID            uuid.UUID
	EventType     string
	Exchange      string
	RoutingKey    string
	Payload       []byte
	Traceparent   *string
	CorrelationID *string
}

// OutboxPublisher publishes a single outbox message to the broker and returns
// only after the broker has confirmed receipt (or an error if it has not).
type OutboxPublisher interface {
	Publish(ctx context.Context, msg OutboxMessage) error
}
