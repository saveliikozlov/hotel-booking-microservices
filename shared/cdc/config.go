package cdc

import (
	"fmt"
	"strings"
	"time"
)

const (
	defaultRetryBackoff  = time.Second
	defaultMaxEOFRetries = 10
)

// Config identifies one CDC topic and the consumer group projecting it.
type Config struct {
	Brokers      []string
	Topic        string
	GroupID      string
	ClientID     string
	RetryBackoff time.Duration
	// MaxEOFRetries is the number of consecutive EOFs we tolerate before
	// treating the Kafka reader as stuck. Short EOF bursts can happen while the
	// reader is recovering; a long streak means Run should exit so the caller can
	// create a fresh reader.
	MaxEOFRetries int
}

func (c Config) withDefaults() Config {
	if c.RetryBackoff == 0 {
		c.RetryBackoff = defaultRetryBackoff
	}
	if c.MaxEOFRetries == 0 {
		c.MaxEOFRetries = defaultMaxEOFRetries
	}
	return c
}

func (c Config) validate() error {
	if len(c.Brokers) == 0 {
		return fmt.Errorf("cdc brokers are required")
	}
	for _, broker := range c.Brokers {
		if strings.TrimSpace(broker) == "" {
			return fmt.Errorf("cdc broker cannot be empty")
		}
	}
	if strings.TrimSpace(c.Topic) == "" {
		return fmt.Errorf("cdc topic is required")
	}
	if strings.TrimSpace(c.GroupID) == "" {
		return fmt.Errorf("cdc consumer group is required")
	}
	if strings.TrimSpace(c.ClientID) == "" {
		return fmt.Errorf("cdc client id is required")
	}
	if c.RetryBackoff < 0 {
		return fmt.Errorf("cdc retry backoff cannot be negative")
	}
	if c.MaxEOFRetries < 0 {
		return fmt.Errorf("cdc max eof retries cannot be negative")
	}
	return nil
}
