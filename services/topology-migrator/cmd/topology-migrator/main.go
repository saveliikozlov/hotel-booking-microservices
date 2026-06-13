package main

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/services/topology-migrator/internal/topology"
	"github.com/SE610-Distributed-Systems-2-26/hotel-booking-system/shared/messaging/contract"

	amqp "github.com/rabbitmq/amqp091-go"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	uri, err := amqpURI()
	if err != nil {
		logger.Error("invalid rabbitmq config", "error", err)
		os.Exit(1)
	}

	conn, err := amqp.Dial(uri.String())
	if err != nil {
		logger.Error("dial rabbitmq", "error", err)
		os.Exit(1)
	}
	defer func() { _ = conn.Close() }()

	ch, err := conn.Channel()
	if err != nil {
		logger.Error("open channel", "error", err)
		os.Exit(1)
	}
	defer func() { _ = ch.Close() }()

	if err := topology.Declare(ch); err != nil {
		logger.Error("declare topology", "error", err)
		os.Exit(1)
	}

	logger.Info("topology declared",
		"host", uri.Host,
		"vhost", uri.Vhost,
		"exchange", contract.Exchange,
		"queue", contract.Queue,
		"dead_letter_exchange", contract.DeadLetterExchange,
		"dead_letter_queue", contract.DeadLetterQueue,
	)
}

func amqpURI() (amqp.URI, error) {
	portStr := getenv("RABBITMQ_PORT", "5672")
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return amqp.URI{}, fmt.Errorf("RABBITMQ_PORT %q: %w", portStr, err)
	}
	return amqp.URI{
		Scheme:   "amqp",
		Host:     getenv("RABBITMQ_HOST", "localhost"),
		Port:     port,
		Username: getenv("RABBITMQ_USER", "guest"),
		Password: getenv("RABBITMQ_PASSWORD", "guest"),
		Vhost:    getenv("RABBITMQ_VHOST", "/"),
	}, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
