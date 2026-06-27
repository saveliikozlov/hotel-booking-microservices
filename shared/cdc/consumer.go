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
	newSource func() messageSource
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
	// Each Run builds its own reader so a restart after a failure reconnects
	// instead of reusing a kafka-go reader that was closed on the prior exit.
	return newConsumerFromFactory(config, func() messageSource { return newKafkaSource(config) }, projector, logger), nil
}

// newConsumer injects a single source reused across Run calls. Tests that only
// invoke Run once use this; recreation behavior is covered with a factory.
func newConsumer(config Config, source messageSource, projector Projector, logger *slog.Logger) *Consumer {
	return newConsumerFromFactory(config, func() messageSource { return source }, projector, logger)
}

func newConsumerFromFactory(config Config, newSource func() messageSource, projector Projector, logger *slog.Logger) *Consumer {
	config = config.withDefaults()
	if logger == nil {
		logger = slog.Default()
	}
	return &Consumer{config: config, newSource: newSource, projector: projector, logger: logger}
}

// Run consumes records until cancellation or an unrecoverable fetch error.
// A non-nil error means the reader is spent; the caller should back off and
// call Run again to reconnect with a fresh reader.
func (c *Consumer) Run(ctx context.Context) (runErr error) {
	source := c.newSource()
	c.logger.InfoContext(ctx, "cdc consumer started",
		"topic", c.config.Topic,
		"group_id", c.config.GroupID,
		"client_id", c.config.ClientID,
	)
	defer func() {
		if err := source.Close(); err != nil && runErr == nil {
			runErr = fmt.Errorf("close cdc consumer: %w", err)
		}
		c.logger.InfoContext(context.WithoutCancel(ctx), "cdc consumer stopped",
			"topic", c.config.Topic,
			"group_id", c.config.GroupID,
		)
	}()

	eofStreak := 0
	for {
		message, err := source.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			if errors.Is(err, io.EOF) {
				// EOF usually means the reader is temporarily recovering or already stuck.
				// Try the same reader a few times so short blips do not force a group rejoin.
				// If EOF keeps repeating, exit Run and let the caller build a fresh reader.
				eofStreak++
				if eofStreak >= c.config.MaxEOFRetries {
					return fmt.Errorf("fetch cdc message: persistent EOF after %d attempts", eofStreak)
				}
				c.logger.DebugContext(ctx, "cdc fetch returned EOF; retrying on same reader",
					"topic", c.config.Topic,
					"group_id", c.config.GroupID,
					"eof_streak", eofStreak,
				)
				if err := c.waitForRetry(ctx); err != nil {
					return nil
				}
				continue
			}
			return fmt.Errorf("fetch cdc message: %w", err)
		}
		eofStreak = 0

		if err := c.projectWithRetry(ctx, message); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			return err
		}
		if err := c.commitWithRetry(ctx, source, message); err != nil {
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

func (c *Consumer) commitWithRetry(ctx context.Context, source messageSource, message Message) error {
	for attempt := 1; ; attempt++ {
		err := source.CommitMessage(ctx, message)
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
