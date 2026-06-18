package rabbitmq

import (
	"log/slog"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

// channelProvider is the subset of *amqp.Connection the publisher and consumer
// depend on. Both *amqp.Connection and *Connection satisfy it, so the
// reconnecting wrapper can be substituted without touching their code.
type channelProvider interface {
	Channel() (*amqp.Channel, error)
}

// Connection is a self-healing AMQP connection.
//
// The previous design dialed RabbitMQ once at startup and shared that single
// connection forever. When the broker dropped the connection nothing
// ever re-dialed: every Channel() call returned
// "open channel: Exception" until the pod was restarted, so the outbox
// publisher stalled for the whole outage and messages were abandoned. Connection
// re-dials lazily on the next Channel() call once it sees the underlying
// connection is closed, so a transient broker blip self-heals within one outbox
// cycle instead of stranding messages.
type Connection struct {
	uri    string
	logger *slog.Logger

	dialMu sync.Mutex // serialises re-dials so concurrent callers don't race

	mu     sync.RWMutex
	conn   *amqp.Connection
	closed bool
}

// Dial establishes the initial connection. A non-nil error means the broker was
// unreachable at startup; once Dial succeeds, later broker drops are recovered
// automatically.
func Dial(uri string, logger *slog.Logger) (*Connection, error) {
	if logger == nil {
		logger = slog.Default()
	}
	c := &Connection{uri: uri, logger: logger}
	if _, err := c.ensure(); err != nil {
		return nil, err
	}
	return c, nil
}

// Channel opens a channel on a live connection, re-dialing first if the current
// connection is missing or closed.
func (c *Connection) Channel() (*amqp.Channel, error) {
	conn, err := c.ensure()
	if err != nil {
		return nil, err
	}
	return conn.Channel()
}

// ensure returns a live connection, re-dialing if necessary. It is safe for
// concurrent use: the dial is serialised and double-checked so at most one
// re-dial happens per drop.
func (c *Connection) ensure() (*amqp.Connection, error) {
	if conn, ok := c.live(); ok {
		return conn, nil
	}

	c.dialMu.Lock()
	defer c.dialMu.Unlock()
	// Re-check: another goroutine may have re-dialed while we waited for the lock.
	if conn, ok := c.live(); ok {
		return conn, nil
	}
	c.mu.RLock()
	closed := c.closed
	c.mu.RUnlock()
	if closed {
		return nil, amqp.ErrClosed
	}

	conn, err := amqp.Dial(c.uri)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	go c.watch(conn)
	return conn, nil
}

func (c *Connection) live() (*amqp.Connection, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed || c.conn == nil || c.conn.IsClosed() {
		return nil, false
	}
	return c.conn, true
}

// watch logs when the broker drops the connection. The re-dial itself happens
// lazily in ensure() on the next Channel() call, which keeps recovery
// single-threaded and avoids racing reconnect loops.
func (c *Connection) watch(conn *amqp.Connection) {
	reason, ok := <-conn.NotifyClose(make(chan *amqp.Error, 1))
	if !ok || reason == nil {
		return // graceful close
	}
	c.logger.Warn("rabbitmq connection closed; will re-dial on next use", "error", reason)
}

// Close shuts the connection down permanently; subsequent Channel() calls fail
// fast with amqp.ErrClosed instead of re-dialing.
func (c *Connection) Close() error {
	c.mu.Lock()
	c.closed = true
	conn := c.conn
	c.conn = nil
	c.mu.Unlock()
	if conn != nil {
		return conn.Close()
	}
	return nil
}
