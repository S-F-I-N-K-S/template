package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

type metrics interface {
	RecordPublishDuration(ctx context.Context, seconds float64, destination string)
}

type Producer struct {
	cl *kgo.Client
	m  metrics
}

func NewProducer(cl *kgo.Client, m metrics) *Producer {
	return &Producer{cl: cl, m: m}
}

type Message struct {
	Topic   string
	Key     []byte
	Headers map[string]string
	Value   []byte
}

func (p *Producer) Publish(ctx context.Context, msg Message) error {
	rec := &kgo.Record{
		Topic: msg.Topic,
		Key:   msg.Key,
		Value: msg.Value,
	}
	for k, v := range msg.Headers {
		rec.Headers = append(rec.Headers, kgo.RecordHeader{Key: k, Value: []byte(v)})
	}

	start := time.Now()
	res := p.cl.ProduceSync(ctx, rec)
	p.m.RecordPublishDuration(ctx, time.Since(start).Seconds(), msg.Topic)

	if err := res.FirstErr(); err != nil {
		return fmt.Errorf("produce to %s: %w", msg.Topic, err)
	}
	return nil
}

func (p *Producer) Close() {
	p.cl.Close()
}
