package app

import (
	"context"

	"github.com/google/uuid"
)

type OutboxMessage struct {
	ID            uuid.UUID
	EventType     string
	Exchange      string
	RoutingKey    string
	Payload       []byte
	Traceparent   *string
	CorrelationID *string
}

type OutboxPublisher interface {
	Publish(ctx context.Context, message OutboxMessage) error
}
