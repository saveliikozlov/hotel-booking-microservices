package cdc

import (
	"testing"
	"time"
)

func TestKafkaSourceUsesConsumerGroupAndSynchronousCommits(t *testing.T) {
	source := newKafkaSource(validConfig())
	defer func() { _ = source.Close() }()

	cfg := source.reader.Config()
	if cfg.Topic != "team-04.hotel.public.rooms" {
		t.Fatalf("topic = %q", cfg.Topic)
	}
	if cfg.GroupID != "team-04-booking-room-replica" {
		t.Fatalf("group id = %q", cfg.GroupID)
	}
	if cfg.CommitInterval != 0*time.Second {
		t.Fatalf("commit interval = %s, want synchronous commits", cfg.CommitInterval)
	}
	if cfg.Dialer == nil || cfg.Dialer.ClientID != "booking-service" {
		t.Fatalf("client id is not configured: %+v", cfg.Dialer)
	}
}
