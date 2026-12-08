package kafka

import (
	"context"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

type ConsumedMessage struct {
	Topic     string
	Partition int32
	Offset    int64
	Key       []byte
	Value     []byte
	Headers   map[string]string
	Timestamp time.Time
}

type Handler interface {
	Handle(ctx context.Context, msg ConsumedMessage) error
}

type logger interface {
	InfoCtx(ctx context.Context, msg string, args ...any)
	ErrorCtx(ctx context.Context, msg string, args ...any)
}

type Consumer struct {
	cl      *kgo.Client
	handler Handler
	dlq     *DLQSink
	log     logger
}

func NewConsumer(cl *kgo.Client, handler Handler, dlq *DLQSink, log logger) *Consumer {
	return &Consumer{cl: cl, handler: handler, dlq: dlq, log: log}
}

func (c *Consumer) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		fetches := c.cl.PollFetches(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		for _, fetchErr := range fetches.Errors() {
			c.log.ErrorCtx(ctx, "kafka fetch error",
				"topic", fetchErr.Topic, "partition", fetchErr.Partition, "err", fetchErr.Err)
		}

		var wg sync.WaitGroup
		fetches.EachPartition(func(p kgo.FetchTopicPartition) {
			wg.Add(1)
			go func(p kgo.FetchTopicPartition) {
				defer wg.Done()
				c.processPartition(ctx, p)
			}(p)
		})
		wg.Wait()
	}
}

func (c *Consumer) processPartition(ctx context.Context, p kgo.FetchTopicPartition) {
	for _, rec := range p.Records {
		if ctx.Err() != nil {
			return
		}

		msg := toConsumedMessage(rec)

		err := c.handler.Handle(ctx, msg)
		if err != nil {
			dlqCtx := context.WithoutCancel(ctx)
			if dlqErr := c.dlq.Send(dlqCtx, msg, err); dlqErr != nil {
				c.log.ErrorCtx(ctx, "failed to publish message to dlq, will retry on redelivery",
					"topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset,
					"original_err", err, "dlq_err", dlqErr)
				return // не коммитим — сообщение придёт повторно
			}
		}

		commitCtx := context.WithoutCancel(ctx)
		if commitErr := c.cl.CommitRecords(commitCtx, rec); commitErr != nil {
			c.log.ErrorCtx(ctx, "failed to commit offset",
				"topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset, "err", commitErr)
			return
		}
	}
}

func toConsumedMessage(rec *kgo.Record) ConsumedMessage {
	headers := make(map[string]string, len(rec.Headers))
	for _, h := range rec.Headers {
		headers[h.Key] = string(h.Value)
	}
	return ConsumedMessage{
		Topic:     rec.Topic,
		Partition: rec.Partition,
		Offset:    rec.Offset,
		Key:       rec.Key,
		Value:     rec.Value,
		Headers:   headers,
		Timestamp: rec.Timestamp,
	}
}

func (c *Consumer) Close() {
	c.cl.Close()
}
