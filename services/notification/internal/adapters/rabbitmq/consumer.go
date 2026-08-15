package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/platform/correlation"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	tracerName                  = "notification-service/rabbitmq"
	notificationConsumerTag     = "notification-service"
	defaultConsumerDrainTimeout = 15 * time.Second
)

type Handler interface {
	Handle(context.Context, contract.BookingConfirmed) error
}

type HandlerFunc func(context.Context, contract.BookingConfirmed) error

func (f HandlerFunc) Handle(ctx context.Context, event contract.BookingConfirmed) error {
	return f(ctx, event)
}

type deliveryChannel interface {
	Qos(prefetchCount, prefetchSize int, global bool) error
	Consume(queue, consumer string, autoAck, exclusive, noLocal, noWait bool, args amqp.Table) (<-chan amqp.Delivery, error)
	Cancel(consumer string, noWait bool) error
	Close() error
}

type Consumer struct {
	openChannel  func() (deliveryChannel, error)
	handler      Handler
	maxRetries   int
	drainTimeout time.Duration
	logger       *slog.Logger
	metrics      Recorder
}

func NewConsumer(conn channelProvider, handler Handler, maxRetries int, logger *slog.Logger, recorders ...Recorder) *Consumer {
	if maxRetries < 1 {
		maxRetries = contract.MaxRetries
	}
	if logger == nil {
		logger = slog.Default()
	}
	metrics := Recorder(NoopRecorder{})
	if len(recorders) > 0 && recorders[0] != nil {
		metrics = recorders[0]
	}
	consumer := &Consumer{
		handler:      handler,
		maxRetries:   maxRetries,
		drainTimeout: defaultConsumerDrainTimeout,
		logger:       logger,
		metrics:      metrics,
	}
	if conn != nil {
		consumer.openChannel = func() (deliveryChannel, error) { return conn.Channel() }
	}
	return consumer
}

func (c *Consumer) Start(ctx context.Context) error {
	if c.openChannel == nil {
		return errors.New("open consumer channel is not configured")
	}
	ch, err := c.openChannel()
	if err != nil {
		return fmt.Errorf("open channel: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Qos(1, 0, false); err != nil {
		return fmt.Errorf("set qos: %w", err)
	}
	deliveries, err := ch.Consume(contract.NotificationCommandsQueue, notificationConsumerTag, false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %q: %w", contract.NotificationCommandsQueue, err)
	}

	c.logger.InfoContext(ctx, "notification consumer started", "queue", contract.NotificationCommandsQueue)
	for {
		if ctx.Err() != nil {
			return c.cancelDeliveriesWithin(ch, c.drainTimeout)
		}
		select {
		case <-ctx.Done():
			return c.cancelDeliveriesWithin(ch, c.drainTimeout)
		case delivery, ok := <-deliveries:
			if !ok {
				return fmt.Errorf("delivery stream closed")
			}
			stopped, err := c.processWithDrain(ctx, ch, delivery)
			if err != nil {
				return err
			}
			if stopped {
				return nil
			}
		}
	}
}

func (c *Consumer) processWithDrain(ctx context.Context, ch deliveryChannel, delivery amqp.Delivery) (bool, error) {
	processingCtx, cancelProcessing := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelProcessing()

	var cancelOnce sync.Once
	var shutdownMu sync.Mutex
	var cancelErr error
	cancelDone := make(chan struct{})
	startCancellation := func() {
		cancelOnce.Do(func() {
			go func() {
				cancelErr = c.cancelDeliveries(ch)
				close(cancelDone)
			}()
		})
	}
	settle := func(action func() error) error {
		shutdownMu.Lock()
		if err := processingCtx.Err(); err != nil {
			shutdownMu.Unlock()
			return err
		}
		if ctx.Err() == nil {
			defer shutdownMu.Unlock()
			return action()
		}
		startCancellation()
		shutdownMu.Unlock()

		select {
		case <-cancelDone:
			if cancelErr != nil {
				return cancelErr
			}
		case <-processingCtx.Done():
			return processingCtx.Err()
		}
		if err := processingCtx.Err(); err != nil {
			return err
		}
		return action()
	}

	processed := make(chan error, 1)
	go func() { processed <- c.processDeliveryWithSettlement(processingCtx, delivery, settle) }()

	select {
	case err := <-processed:
		return false, err
	case <-ctx.Done():
		c.logger.Info("notification consumer draining", "timeout", c.drainTimeout)
		shutdownMu.Lock()
		startCancellation()
		shutdownMu.Unlock()
		timer := time.NewTimer(c.drainTimeout)
		defer timer.Stop()

		var processErr error
		cancelled := cancelDone
		for cancelled != nil || processed != nil {
			select {
			case <-cancelled:
				cancelled = nil
			case processErr = <-processed:
				processed = nil
			case <-timer.C:
				cancelProcessing()
				return true, fmt.Errorf("drain in-flight delivery: %w", context.DeadlineExceeded)
			}
		}
		if processErr != nil {
			return true, processErr
		}
		if cancelErr != nil {
			return true, cancelErr
		}
		c.logger.Info("notification consumer drained")
		return true, nil
	}
}

func (c *Consumer) cancelDeliveries(ch deliveryChannel) error {
	if err := ch.Cancel(notificationConsumerTag, false); err != nil && !errors.Is(err, amqp.ErrClosed) {
		return fmt.Errorf("cancel consumer %q: %w", notificationConsumerTag, err)
	}
	return nil
}

func (c *Consumer) cancelDeliveriesWithin(ch deliveryChannel, timeout time.Duration) error {
	cancelled := make(chan error, 1)
	go func() { cancelled <- c.cancelDeliveries(ch) }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case err := <-cancelled:
		return err
	case <-timer.C:
		return fmt.Errorf("cancel deliveries: %w", context.DeadlineExceeded)
	}
}

func (c *Consumer) processDelivery(ctx context.Context, delivery amqp.Delivery) error {
	return c.processDeliveryWithSettlement(ctx, delivery, func(action func() error) error { return action() })
}

func (c *Consumer) processDeliveryWithSettlement(
	ctx context.Context,
	delivery amqp.Delivery,
	settle func(func() error) error,
) error {
	startedAt := time.Now()
	deliveryCtx := withCorrelation(ctx, delivery)
	deliveryCtx = propagation.TraceContext{}.Extract(deliveryCtx, headerCarrier(delivery.Headers))
	deliveryCtx, span := otel.Tracer(tracerName).Start(deliveryCtx, "rabbitmq consume "+contract.EventBookingConfirmed,
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(consumeAttributes(delivery)...),
	)
	defer span.End()

	lastErr := errors.New("notification message processing failed before any retry attempt")
	for attempt := 1; attempt <= c.maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		event, err := decodeDelivery(delivery)
		if err == nil {
			err = c.handler.Handle(deliveryCtx, event)
		}
		if err == nil {
			if ackErr := settle(func() error { return delivery.Ack(false) }); ackErr != nil {
				return fmt.Errorf("ack delivery %d: %w", delivery.DeliveryTag, ackErr)
			}
			c.metrics.AddConsumed(deliveryCtx, 1, StatusSuccess)
			c.metrics.RecordProcessingDuration(deliveryCtx, time.Since(startedAt))
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		lastErr = err
		c.logger.WarnContext(deliveryCtx, "notification message processing failed",
			"queue", contract.NotificationCommandsQueue,
			"attempt", attempt,
			"maxRetries", c.maxRetries,
			"error", err,
		)
	}

	span.RecordError(lastErr)
	span.SetStatus(codes.Error, lastErr.Error())
	if nackErr := settle(func() error { return delivery.Nack(false, false) }); nackErr != nil {
		return fmt.Errorf("nack delivery %d: %w", delivery.DeliveryTag, nackErr)
	}
	c.metrics.AddConsumed(deliveryCtx, 1, StatusFailure)
	c.metrics.RecordProcessingDuration(deliveryCtx, time.Since(startedAt))
	c.metrics.AddDeadLettered(deliveryCtx, 1)
	c.logger.ErrorContext(deliveryCtx, "notification message dead-lettered",
		"queue", contract.NotificationCommandsQueue,
		"error", lastErr,
	)
	return nil
}

func consumeAttributes(delivery amqp.Delivery) []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String("messaging.system", "rabbitmq"),
		attribute.String("messaging.destination.name", contract.NotificationCommandsQueue),
		attribute.String("messaging.operation", "process"),
		attribute.String("messaging.message.id", delivery.MessageId),
	}
}

type headerCarrier amqp.Table

func (c headerCarrier) Get(key string) string {
	switch v := c[key].(type) {
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return ""
	}
}

func (c headerCarrier) Set(key, value string) { c[key] = value }

func (c headerCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for key := range c {
		keys = append(keys, key)
	}
	return keys
}

func decodeDelivery(delivery amqp.Delivery) (contract.BookingConfirmed, error) {
	eventType := headerString(delivery.Headers, contract.HeaderEventType)
	if eventType != contract.EventBookingConfirmed {
		return contract.BookingConfirmed{}, fmt.Errorf("unexpected event_type %q", eventType)
	}
	var event contract.BookingConfirmed
	if err := json.Unmarshal(delivery.Body, &event); err != nil {
		return contract.BookingConfirmed{}, fmt.Errorf("decode booking event: %w", err)
	}
	return event, nil
}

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
