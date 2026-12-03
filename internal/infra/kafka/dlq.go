package kafka

import (
	"context"
	"strconv"
	"time"
)

type DLQSink struct {
	producer *Producer
	topic    string
}

func NewDLQSink(producer *Producer, topic string) *DLQSink {
	return &DLQSink{producer: producer, topic: topic}
}

func (s *DLQSink) Send(ctx context.Context, original ConsumedMessage, cause error) error {
	headers := make(map[string]string, len(original.Headers)+5)
	for k, v := range original.Headers {
		headers[k] = v
	}
	headers["dlq.reason"] = "processing_error"
	headers["dlq.error"] = cause.Error()
	headers["dlq.original_topic"] = original.Topic
	headers["dlq.original_partition"] = strconv.FormatInt(int64(original.Partition), 10)
	headers["dlq.original_offset"] = strconv.FormatInt(original.Offset, 10)
	headers["dlq.occurred_at"] = time.Now().UTC().Format(time.RFC3339Nano)

	return s.producer.Publish(ctx, Message{
		Topic:   s.topic,
		Key:     original.Key,
		Headers: headers,
		Value:   original.Value,
	})
}
