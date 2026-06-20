package cdc

import (
	"fmt"
	"strings"
	"time"
)

const defaultRetryBackoff = time.Second

// Config identifies one CDC topic and the consumer group projecting it.
type Config struct {
	Brokers      []string
	Topic        string
	GroupID      string
	ClientID     string
	RetryBackoff time.Duration
}

func (c Config) withDefaults() Config {
	if c.RetryBackoff == 0 {
		c.RetryBackoff = defaultRetryBackoff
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
	return nil
}
