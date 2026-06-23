// Package cdc provides reusable Kafka consumers for local read-model projectors.
package cdc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"
)

// Header is a Kafka record header.
type Header struct {
	Key   string
	Value []byte
}

// Message contains a CDC record and the Kafka metadata needed for diagnostics.
type Message struct {
	Topic     string
	Partition int
	Offset    int64
	Key       []byte
	Value     []byte
	Timestamp time.Time
	Headers   []Header
}

// Projector applies a CDC record to a local read model.
type Projector interface {
	Project(context.Context, Message) error
}

type messageSource interface {
	FetchMessage(context.Context) (Message, error)
	CommitMessage(context.Context, Message) error
	Close() error
}

// Consumer projects Kafka records and commits their offsets only after success.
type Consumer struct {
	config    Config
	source    messageSource
	projector Projector
	logger    *slog.Logger
}

// NewConsumer creates a consumer for one topic and consumer group.
func NewConsumer(config Config, projector Projector, logger *slog.Logger) (*Consumer, error) {
	config = config.withDefaults()
	if err := config.validate(); err != nil {
		return nil, err
	}
	if projector == nil {
		return nil, fmt.Errorf("cdc projector is required")
	}
	return newConsumer(config, newKafkaSource(config), projector, logger), nil
}

func newConsumer(config Config, source messageSource, projector Projector, logger *slog.Logger) *Consumer {
	config = config.withDefaults()
	if logger == nil {
		logger = slog.Default()
	}
	return &Consumer{config: config, source: source, projector: projector, logger: logger}
}

// Run consumes records until cancellation or an unrecoverable processing error.
func (c *Consumer) Run(ctx context.Context) (runErr error) {
	c.logger.InfoContext(ctx, "cdc consumer started",
		"topic", c.config.Topic,
		"group_id", c.config.GroupID,
		"client_id", c.config.ClientID,
	)
	defer func() {
		if err := c.source.Close(); err != nil && runErr == nil {
			runErr = fmt.Errorf("close cdc consumer: %w", err)
		}
		c.logger.InfoContext(context.WithoutCancel(ctx), "cdc consumer stopped",
			"topic", c.config.Topic,
			"group_id", c.config.GroupID,
		)
	}()

	idle := false
	for {
		message, err := c.source.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			if errors.Is(err, io.EOF) {
				// No partition assigned — idle standby in the consumer group.
				// Stay in the group without closing the reader so a rebalance
				// can hand us the partition without a full rejoin.
				if !idle {
					c.logger.InfoContext(ctx, "cdc consumer became standby; no partition assigned",
						"topic", c.config.Topic,
						"group_id", c.config.GroupID,
					)
					idle = true
				}
				if err := c.waitForRetry(ctx); err != nil {
					return nil
				}
				continue
			}
			return fmt.Errorf("fetch cdc message: %w", err)
		}

		if idle {
			c.logger.InfoContext(ctx, "cdc consumer acquired partition; now active",
				"topic", message.Topic,
				"partition", message.Partition,
				"group_id", c.config.GroupID,
			)
			idle = false
		}

		if err := c.projectWithRetry(ctx, message); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			return err
		}
		if err := c.commitWithRetry(ctx, message); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			return err
		}

		c.logger.InfoContext(ctx, "cdc message projected and committed",
			"topic", message.Topic,
			"partition", message.Partition,
			"offset", message.Offset,
			"group_id", c.config.GroupID,
		)
	}
}

func (c *Consumer) projectWithRetry(ctx context.Context, message Message) error {
	for attempt := 1; ; attempt++ {
		err := c.projector.Project(ctx, message)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.logger.WarnContext(ctx, "cdc projection failed; retrying",
			"topic", message.Topic,
			"partition", message.Partition,
			"offset", message.Offset,
			"group_id", c.config.GroupID,
			"attempt", attempt,
			"error", err,
		)
		if err := c.waitForRetry(ctx); err != nil {
			return err
		}
	}
}

func (c *Consumer) commitWithRetry(ctx context.Context, message Message) error {
	for attempt := 1; ; attempt++ {
		err := c.source.CommitMessage(ctx, message)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		c.logger.WarnContext(ctx, "cdc offset commit failed; retrying",
			"topic", message.Topic,
			"partition", message.Partition,
			"offset", message.Offset,
			"group_id", c.config.GroupID,
			"attempt", attempt,
			"error", err,
		)
		if err := c.waitForRetry(ctx); err != nil {
			return err
		}
	}
}

func (c *Consumer) waitForRetry(ctx context.Context) error {
	timer := time.NewTimer(c.config.RetryBackoff)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
