//go:build integration

package topology_test

import (
	"context"
	"testing"
	"time"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/topology-migrator/internal/topology"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/testcontainers/testcontainers-go/modules/rabbitmq"
)

func TestDeclareCreatesFullTopology(t *testing.T) {
	ctx := context.Background()

	ctr, err := rabbitmq.Run(ctx, "rabbitmq:3.13-management-alpine")
	if err != nil {
		t.Fatalf("start rabbitmq container: %v", err)
	}
	t.Cleanup(func() { _ = ctr.Terminate(context.Background()) })

	amqpURL, err := ctr.AmqpURL(ctx)
	if err != nil {
		t.Fatalf("amqp url: %v", err)
	}

	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ch, err := conn.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}
	t.Cleanup(func() { _ = ch.Close() })

	if err := topology.Declare(ch); err != nil {
		t.Fatalf("Declare (first): %v", err)
	}
	if err := topology.Declare(ch); err != nil {
		t.Fatalf("Declare (second, idempotent): %v", err)
	}

	assertExchange(t, conn, contract.Exchange)
	assertExchange(t, conn, contract.DeadLetterExchange)
	assertQueue(t, conn, contract.Queue)
	assertQueue(t, conn, contract.DeadLetterQueue)

	body := []byte(`{"event":"booking.created"}`)
	if err := ch.PublishWithContext(ctx, contract.Exchange, contract.RoutingKey, false, false,
		amqp.Publishing{ContentType: "application/json", Body: body}); err != nil {
		t.Fatalf("publish to exchange %q: %v", contract.Exchange, err)
	}

	msg := getWithin(t, ch, contract.Queue, 5*time.Second)
	if string(msg.Body) != string(body) {
		t.Fatalf("main queue body = %q, want %q", msg.Body, body)
	}

	if err := msg.Nack(false, false); err != nil {
		t.Fatalf("nack: %v", err)
	}

	dead := getWithin(t, ch, contract.DeadLetterQueue, 5*time.Second)
	if string(dead.Body) != string(body) {
		t.Fatalf("dead-letter queue body = %q, want %q", dead.Body, body)
	}
}

func assertExchange(t *testing.T, conn *amqp.Connection, name string) {
	t.Helper()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}
	defer func() { _ = ch.Close() }()
	if err := ch.ExchangeDeclarePassive(name, "topic", true, false, false, false, nil); err != nil {
		t.Errorf("exchange %q missing: %v", name, err)
	}
}

func assertQueue(t *testing.T, conn *amqp.Connection, name string) {
	t.Helper()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}
	defer func() { _ = ch.Close() }()
	if _, err := ch.QueueDeclarePassive(name, true, false, false, false, nil); err != nil {
		t.Errorf("queue %q missing: %v", name, err)
	}
}

func getWithin(t *testing.T, ch *amqp.Channel, queue string, timeout time.Duration) amqp.Delivery {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		msg, ok, err := ch.Get(queue, false)
		if err != nil {
			t.Fatalf("get from %q: %v", queue, err)
		}
		if ok {
			return msg
		}
		if time.Now().After(deadline) {
			t.Fatalf("no message in %q within %s", queue, timeout)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
