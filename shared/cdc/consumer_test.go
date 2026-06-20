package cdc

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type sourceStub struct {
	messages    []Message
	fetchErr    error
	commitErr   error
	events      []string
	fetchCalls  int
	commitCalls int
	closed      bool
}

func (s *sourceStub) FetchMessage(ctx context.Context) (Message, error) {
	s.fetchCalls++
	if len(s.messages) == 0 {
		if s.fetchErr != nil {
			return Message{}, s.fetchErr
		}
		<-ctx.Done()
		return Message{}, ctx.Err()
	}
	message := s.messages[0]
	s.messages = s.messages[1:]
	s.events = append(s.events, "fetch")
	return message, nil
}

func (s *sourceStub) CommitMessage(context.Context, Message) error {
	s.commitCalls++
	s.events = append(s.events, "commit")
	return s.commitErr
}

func (s *sourceStub) Close() error {
	s.closed = true
	return nil
}

type projectorFunc func(context.Context, Message) error

func (f projectorFunc) Project(ctx context.Context, message Message) error {
	return f(ctx, message)
}

func validConfig() Config {
	return Config{
		Brokers:  []string{"kafka.cdc.svc.cluster.local:9092"},
		Topic:    "team-04.hotel.public.rooms",
		GroupID:  "team-04-booking-room-replica",
		ClientID: "booking-service",
	}
}

func TestNewConsumerRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "brokers", mutate: func(cfg *Config) { cfg.Brokers = nil }},
		{name: "topic", mutate: func(cfg *Config) { cfg.Topic = "" }},
		{name: "group", mutate: func(cfg *Config) { cfg.GroupID = "" }},
		{name: "client", mutate: func(cfg *Config) { cfg.ClientID = "" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig()
			tt.mutate(&cfg)
			_, err := NewConsumer(cfg, projectorFunc(func(context.Context, Message) error { return nil }), nil)
			if err == nil {
				t.Fatalf("NewConsumer accepted missing %s", tt.name)
			}
		})
	}

	if _, err := NewConsumer(validConfig(), nil, nil); err == nil {
		t.Fatal("NewConsumer accepted a nil projector")
	}
}

func TestConsumerProjectsBeforeCommitting(t *testing.T) {
	source := &sourceStub{messages: []Message{{Topic: "rooms", Partition: 2, Offset: 41}}}
	ctx, cancel := context.WithCancel(context.Background())
	consumer := newConsumer(validConfig(), source, projectorFunc(func(_ context.Context, message Message) error {
		source.events = append(source.events, "project")
		if message.Offset != 41 {
			t.Fatalf("offset = %d, want 41", message.Offset)
		}
		cancel()
		return nil
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := consumer.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := source.events; len(got) != 3 || got[0] != "fetch" || got[1] != "project" || got[2] != "commit" {
		t.Fatalf("events = %v, want [fetch project commit]", got)
	}
	if source.commitCalls != 1 {
		t.Fatalf("commit calls = %d, want 1", source.commitCalls)
	}
	if !source.closed {
		t.Fatal("source was not closed")
	}
}

func TestConsumerDoesNotCommitFailedProjection(t *testing.T) {
	projectErr := errors.New("database unavailable")
	source := &sourceStub{messages: []Message{{Topic: "rooms", Partition: 0, Offset: 7}}}
	consumer := newConsumer(validConfig(), source, projectorFunc(func(context.Context, Message) error {
		return projectErr
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	err := consumer.Run(context.Background())
	if !errors.Is(err, projectErr) {
		t.Fatalf("Run error = %v, want %v", err, projectErr)
	}
	if source.commitCalls != 0 {
		t.Fatalf("commit calls = %d, want 0", source.commitCalls)
	}
}

func TestConsumerDoesNotFetchNextMessageAfterCommitFailure(t *testing.T) {
	commitErr := errors.New("commit unavailable")
	source := &sourceStub{
		messages:  []Message{{Offset: 7}, {Offset: 8}},
		commitErr: commitErr,
	}
	consumer := newConsumer(validConfig(), source, projectorFunc(func(context.Context, Message) error {
		return nil
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	err := consumer.Run(context.Background())
	if !errors.Is(err, commitErr) {
		t.Fatalf("Run error = %v, want %v", err, commitErr)
	}
	if source.fetchCalls != 1 {
		t.Fatalf("fetch calls = %d, want 1", source.fetchCalls)
	}
}

func TestConsumerCancellationClosesSource(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	source := &sourceStub{}
	consumer := newConsumer(validConfig(), source, projectorFunc(func(context.Context, Message) error {
		return nil
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := consumer.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !source.closed {
		t.Fatal("source was not closed")
	}
}

func TestConsumerReturnsFetchFailure(t *testing.T) {
	fetchErr := errors.New("broker unavailable")
	source := &sourceStub{fetchErr: fetchErr}
	consumer := newConsumer(validConfig(), source, projectorFunc(func(context.Context, Message) error {
		return nil
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := consumer.Run(ctx)
	if !errors.Is(err, fetchErr) {
		t.Fatalf("Run error = %v, want %v", err, fetchErr)
	}
}
