package rabbitmq

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const connectionTimeout = 5 * time.Second

type channelProvider interface {
	Channel() (*amqp.Channel, error)
}

type amqpConnection interface {
	channelProvider
	IsClosed() bool
	NotifyClose(chan *amqp.Error) chan *amqp.Error
	Close() error
}

// Connection reconnects lazily after broker failures and exposes a non-blocking
// readiness state. AMQP operations happen in workers, never in probe handlers.
type Connection struct {
	uri    string
	logger *slog.Logger

	dialMu sync.Mutex
	mu     sync.RWMutex
	conn   amqpConnection
	closed bool
	ready  atomic.Bool
	dial   func(string, time.Duration) (amqpConnection, error)
}

func NewConnection(uri string, logger *slog.Logger) *Connection {
	if logger == nil {
		logger = slog.Default()
	}
	return &Connection{
		uri:    uri,
		logger: logger,
		dial: func(uri string, timeout time.Duration) (amqpConnection, error) {
			return amqp.DialConfig(uri, amqp.Config{Dial: amqp.DefaultDial(timeout)})
		},
	}
}

func (c *Connection) Channel() (*amqp.Channel, error) {
	conn, err := c.ensure()
	if err != nil {
		c.ready.Store(false)
		return nil, err
	}
	channel, err := conn.Channel()
	if err != nil {
		c.markNotReady(conn)
		return nil, err
	}
	c.markReady(conn)
	return channel, nil
}

func (c *Connection) Check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !c.ready.Load() {
		return errors.New("rabbitmq is not ready")
	}
	return nil
}

func (c *Connection) ensure() (amqpConnection, error) {
	if conn, ok := c.live(); ok {
		return conn, nil
	}
	c.dialMu.Lock()
	defer c.dialMu.Unlock()
	if conn, ok := c.live(); ok {
		return conn, nil
	}
	c.mu.RLock()
	closed := c.closed
	c.mu.RUnlock()
	if closed {
		return nil, amqp.ErrClosed
	}
	conn, err := c.dial(c.uri, connectionTimeout)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		_ = conn.Close()
		return nil, amqp.ErrClosed
	}
	c.conn = conn
	c.mu.Unlock()
	go c.watch(conn)
	return conn, nil
}

func (c *Connection) live() (amqpConnection, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed || c.conn == nil || c.conn.IsClosed() {
		return nil, false
	}
	return c.conn, true
}

func (c *Connection) watch(conn amqpConnection) {
	reason, ok := <-conn.NotifyClose(make(chan *amqp.Error, 1))
	c.markNotReady(conn)
	if ok && reason != nil {
		c.logger.Warn("rabbitmq connection closed; will reconnect", "error", reason)
	}
}

func (c *Connection) markReady(conn amqpConnection) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.closed && c.conn == conn && !conn.IsClosed() {
		c.ready.Store(true)
	}
}

func (c *Connection) markNotReady(conn amqpConnection) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.conn == conn {
		c.ready.Store(false)
	}
}

func (c *Connection) Close() error {
	c.mu.Lock()
	c.closed = true
	c.ready.Store(false)
	conn := c.conn
	c.conn = nil
	c.mu.Unlock()
	if conn != nil {
		return conn.Close()
	}
	return nil
}
