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

type DLQMetrics interface {
	DLQDelivered(ctx context.Context)
}

type Consumer struct {
	cl             *kgo.Client
	handler        Handler
	dlq            *DLQSink
	dlqMetrics     DLQMetrics
	messageTimeout time.Duration
	log            logger
}

func NewConsumer(cl *kgo.Client, handler Handler, dlq *DLQSink, dlqMetrics DLQMetrics,
	messageTimeout time.Duration, log logger,
) *Consumer {
	return &Consumer{cl: cl, handler: handler, dlq: dlq, dlqMetrics: dlqMetrics, messageTimeout: messageTimeout, log: log}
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

		var (
			wg      sync.WaitGroup
			mu      sync.Mutex
			rewinds = map[string]map[int32]kgo.EpochOffset{}
		)
		fetches.EachPartition(func(p kgo.FetchTopicPartition) {
			wg.Add(1)
			go func(p kgo.FetchTopicPartition) {
				defer wg.Done()
				if rec, ok := c.processPartition(ctx, p); ok {
					mu.Lock()
					if rewinds[rec.Topic] == nil {
						rewinds[rec.Topic] = map[int32]kgo.EpochOffset{}
					}
					rewinds[rec.Topic][rec.Partition] = kgo.EpochOffset{Epoch: rec.LeaderEpoch, Offset: rec.Offset}
					mu.Unlock()
				}
			}(p)
		})
		wg.Wait()

		if len(rewinds) > 0 {
			c.cl.SetOffsets(rewinds)
		}
		c.cl.AllowRebalance()
	}
}

func (c *Consumer) processPartition(ctx context.Context, p kgo.FetchTopicPartition) (failed *kgo.Record, ok bool) {
	for _, rec := range p.Records {
		if ctx.Err() != nil {
			return nil, false
		}
		if !c.processRecord(ctx, rec) {
			return rec, true
		}
	}
	return nil, false
}

func (c *Consumer) processRecord(ctx context.Context, rec *kgo.Record) bool {
	msg := toConsumedMessage(rec)

	handleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.messageTimeout)
	defer cancel()

	err := c.handler.Handle(handleCtx, msg)
	if err != nil {
		dlqErr := c.dlq.Send(handleCtx, msg, err)
		if dlqErr != nil {
			c.log.ErrorCtx(ctx, "failed to publish message to dlq, will retry on redelivery",
				"topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset,
				"original_err", err, "dlq_err", dlqErr)
			return false
		}
		c.dlqMetrics.DLQDelivered(handleCtx)
	}

	if commitErr := c.cl.CommitRecords(handleCtx, rec); commitErr != nil {
		c.log.ErrorCtx(ctx, "failed to commit offset",
			"topic", rec.Topic, "partition", rec.Partition, "offset", rec.Offset, "err", commitErr)
		return false
	}
	return true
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
