package cdc

import (
	"context"
	"time"

	"github.com/segmentio/kafka-go"
)

const maxMessageBytes = 10 << 20

type kafkaSource struct {
	reader *kafka.Reader
}

func newKafkaSource(config Config) *kafkaSource {
	return &kafkaSource{reader: kafka.NewReader(kafka.ReaderConfig{
		Brokers:        config.Brokers,
		Topic:          config.Topic,
		GroupID:        config.GroupID,
		MinBytes:       1,
		MaxBytes:       maxMessageBytes,
		CommitInterval: 0,
		Dialer: &kafka.Dialer{
			Timeout:  10 * time.Second,
			ClientID: config.ClientID,
		},
	})}
}

func (s *kafkaSource) FetchMessage(ctx context.Context) (Message, error) {
	record, err := s.reader.FetchMessage(ctx)
	if err != nil {
		return Message{}, err
	}
	headers := make([]Header, len(record.Headers))
	for i, header := range record.Headers {
		headers[i] = Header{Key: header.Key, Value: header.Value}
	}
	return Message{
		Topic:     record.Topic,
		Partition: record.Partition,
		Offset:    record.Offset,
		Key:       record.Key,
		Value:     record.Value,
		Timestamp: record.Time,
		Headers:   headers,
	}, nil
}

func (s *kafkaSource) CommitMessage(ctx context.Context, message Message) error {
	headers := make([]kafka.Header, len(message.Headers))
	for i, header := range message.Headers {
		headers[i] = kafka.Header{Key: header.Key, Value: header.Value}
	}
	return s.reader.CommitMessages(ctx, kafka.Message{
		Topic:     message.Topic,
		Partition: message.Partition,
		Offset:    message.Offset,
		Key:       message.Key,
		Value:     message.Value,
		Time:      message.Timestamp,
		Headers:   headers,
	})
}

func (s *kafkaSource) Close() error {
	return s.reader.Close()
}
