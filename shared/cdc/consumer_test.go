package cdc

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type fetchResult struct {
	msg Message
	err error
}

type sourceStub struct {
	messages    []Message
	fetchSeq    []fetchResult
	fetchErr    error
	commitErr   error
	commitErrs  []error
	commitHook  func()
	events      []string
	fetchCalls  int
	commitCalls int
	closed      bool
}

func (s *sourceStub) FetchMessage(ctx context.Context) (Message, error) {
	s.fetchCalls++
	select {
	case <-ctx.Done():
		return Message{}, ctx.Err()
	default:
	}
	if len(s.fetchSeq) > 0 {
		result := s.fetchSeq[0]
		s.fetchSeq = s.fetchSeq[1:]
		if result.err != nil {
			return Message{}, result.err
		}
		s.events = append(s.events, "fetch")
		return result.msg, nil
	}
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
	if len(s.commitErrs) > 0 {
		err := s.commitErrs[0]
		s.commitErrs = s.commitErrs[1:]
		if err == nil && s.commitHook != nil {
			s.commitHook()
		}
		return err
	}
	if s.commitErr == nil && s.commitHook != nil {
		s.commitHook()
	}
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
		Brokers:      []string{"kafka.cdc.svc.cluster.local:9092"},
		Topic:        "team-04.hotel.public.rooms",
		GroupID:      "team-04-booking-room-replica",
		ClientID:     "booking-service",
		RetryBackoff: time.Millisecond,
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

func TestConsumerRetriesSameMessageBeforeCommitting(t *testing.T) {
	projectErr := errors.New("database unavailable")
	source := &sourceStub{messages: []Message{{Topic: "rooms", Partition: 0, Offset: 7}}}
	ctx, cancel := context.WithCancel(context.Background())
	source.commitHook = cancel
	attempts := 0
	consumer := newConsumer(validConfig(), source, projectorFunc(func(context.Context, Message) error {
		attempts++
		if attempts == 1 {
			return projectErr
		}
		return nil
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := consumer.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("projection attempts = %d, want 2", attempts)
	}
	if source.fetchCalls != 2 {
		// One fetch obtains the message and the second observes cancellation.
		t.Fatalf("fetch calls = %d, want 2", source.fetchCalls)
	}
	if source.commitCalls != 1 {
		t.Fatalf("commit calls = %d, want 1", source.commitCalls)
	}
}

func TestConsumerRetriesCommitWithoutProjectingAgain(t *testing.T) {
	commitErr := errors.New("commit unavailable")
	ctx, cancel := context.WithCancel(context.Background())
	source := &sourceStub{
		messages:   []Message{{Topic: "rooms", Offset: 7}, {Topic: "rooms", Offset: 8}},
		commitErrs: []error{commitErr, nil},
		commitHook: cancel,
	}
	projections := 0
	consumer := newConsumer(validConfig(), source, projectorFunc(func(context.Context, Message) error {
		projections++
		return nil
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := consumer.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if projections != 1 {
		t.Fatalf("projections = %d, want 1", projections)
	}
	if source.commitCalls != 2 {
		t.Fatalf("commit calls = %d, want 2", source.commitCalls)
	}
	if len(source.messages) != 1 || source.messages[0].Offset != 8 {
		t.Fatalf("consumer advanced before commit succeeded: %+v", source.messages)
	}
}

func TestConsumerCancellationStopsProjectionRetriesWithoutCommit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	source := &sourceStub{messages: []Message{{Topic: "rooms", Partition: 1, Offset: 12}}}
	attempts := 0
	cfg := validConfig()
	cfg.RetryBackoff = time.Millisecond
	consumer := newConsumer(cfg, source, projectorFunc(func(context.Context, Message) error {
		attempts++
		if attempts == 2 {
			cancel()
		}
		return errors.New("still unavailable")
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := consumer.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("projection attempts = %d, want 2", attempts)
	}
	if source.commitCalls != 0 {
		t.Fatalf("commit calls = %d, want 0", source.commitCalls)
	}
}

func TestConsumerCancellationInterruptsRetryBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	projectionFailed := make(chan struct{})
	source := &sourceStub{messages: []Message{{Topic: "rooms", Offset: 22}}}
	cfg := validConfig()
	cfg.RetryBackoff = time.Hour
	consumer := newConsumer(cfg, source, projectorFunc(func(context.Context, Message) error {
		close(projectionFailed)
		return errors.New("projection failed")
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))
	done := make(chan error, 1)
	go func() { done <- consumer.Run(ctx) }()

	<-projectionFailed
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("consumer did not stop during retry backoff")
	}
}

func TestProjectionRetryLogContainsMessageMetadata(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	source := &sourceStub{messages: []Message{{Topic: "rooms", Partition: 3, Offset: 29}}}
	source.commitHook = cancel
	attempts := 0
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, nil))
	consumer := newConsumer(validConfig(), source, projectorFunc(func(context.Context, Message) error {
		attempts++
		if attempts == 1 {
			return errors.New("temporary failure")
		}
		return nil
	}), logger)

	if err := consumer.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	logOutput := output.String()
	for _, field := range []string{
		`"msg":"cdc projection failed; retrying"`,
		`"topic":"rooms"`,
		`"partition":3`,
		`"offset":29`,
		`"group_id":"team-04-booking-room-replica"`,
		`"attempt":1`,
	} {
		if !strings.Contains(logOutput, field) {
			t.Errorf("retry log does not contain %s: %s", field, logOutput)
		}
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

func TestConsumerRecreatesReaderOnRestart(t *testing.T) {
	// First reader delivers one message, then fetch fails with a non-EOF
	// error (a broker drop). The caller restarts Run, which must build a
	// fresh reader and resume proving a spent reader is never reused.
	dropErr := errors.New("broker dropped")
	first := &sourceStub{messages: []Message{{Topic: "rooms", Offset: 1}}, fetchErr: dropErr}
	ctx, cancel := context.WithCancel(context.Background())
	second := &sourceStub{messages: []Message{{Topic: "rooms", Offset: 2}}, commitHook: cancel}

	built := 0
	sources := []messageSource{first, second}
	factory := func() messageSource {
		s := sources[built]
		built++
		return s
	}

	var projected []int64
	consumer := newConsumerFromFactory(validConfig(), factory, projectorFunc(func(_ context.Context, message Message) error {
		projected = append(projected, message.Offset)
		return nil
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := consumer.Run(context.Background()); !errors.Is(err, dropErr) {
		t.Fatalf("first Run error = %v, want %v", err, dropErr)
	}
	if err := consumer.Run(ctx); err != nil {
		t.Fatalf("second Run: %v", err)
	}

	if built != 2 {
		t.Fatalf("readers built = %d, want 2 (reader recreated on restart)", built)
	}
	if !first.closed || !second.closed {
		t.Fatalf("both readers must be closed: first=%v second=%v", first.closed, second.closed)
	}
	if len(projected) != 2 || projected[0] != 1 || projected[1] != 2 {
		t.Fatalf("projected offsets = %v, want [1 2]", projected)
	}
}

func TestConsumerStopsAfterPersistentEOF(t *testing.T) {
	source := &sourceStub{fetchErr: io.EOF}
	cfg := validConfig()
	cfg.MaxEOFRetries = 3
	consumer := newConsumer(cfg, source, projectorFunc(func(context.Context, Message) error {
		return nil
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := consumer.Run(ctx)
	if err == nil || !strings.Contains(err.Error(), "persistent EOF") {
		t.Fatalf("Run error = %v, want persistent EOF", err)
	}
	if source.fetchCalls != 3 {
		t.Fatalf("fetch calls = %d, want 3", source.fetchCalls)
	}
}

func TestConsumerResetsEOFStreakAfterMessage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	source := &sourceStub{
		fetchSeq: []fetchResult{
			{err: io.EOF},
			{err: io.EOF},
			{msg: Message{Topic: "rooms", Offset: 5}},
		},
		commitHook: cancel,
	}
	cfg := validConfig()
	cfg.MaxEOFRetries = 3 // two transient EOFs must not trip the limit
	projections := 0
	consumer := newConsumer(cfg, source, projectorFunc(func(context.Context, Message) error {
		projections++
		return nil
	}), slog.New(slog.NewTextHandler(io.Discard, nil)))

	if err := consumer.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if projections != 1 {
		t.Fatalf("projections = %d, want 1", projections)
	}
}
