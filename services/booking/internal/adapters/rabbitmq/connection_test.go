package rabbitmq

import (
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Dial against a closed port must fail fast rather than block, so startup
// surfaces an unreachable broker instead of hanging.
func TestDialFailsOnUnreachableBroker(t *testing.T) {
	if _, err := Dial("amqp://guest:guest@127.0.0.1:1/", nil); err == nil {
		t.Fatal("Dial to a closed port should return an error")
	}
}

// After Close the connection must fail fast and must not silently re-dial, so a
// shutting-down service does not resurrect the broker link.
func TestChannelAfterCloseDoesNotReDial(t *testing.T) {
	c := &Connection{uri: "amqp://guest:guest@127.0.0.1:1/"}
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err := c.Channel()
	if err != amqp.ErrClosed {
		t.Fatalf("Channel after Close = %v, want amqp.ErrClosed (no re-dial)", err)
	}
}

// *Connection must satisfy the channelProvider interface the publisher and
// consumer depend on.
func TestConnectionSatisfiesChannelProvider(t *testing.T) {
	var _ channelProvider = (*Connection)(nil)
	var _ channelProvider = (*amqp.Connection)(nil)
}
