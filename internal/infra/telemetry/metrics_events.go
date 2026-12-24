package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type EventMetrics struct {
	published metric.Int64Counter
}

func NewEventMetrics(m metric.Meter) (*EventMetrics, error) {
	published, err := m.Int64Counter("tripgo.events.published",
		metric.WithDescription("Number of domain events published to Kafka, by event type and result"))
	if err != nil {
		return nil, err
	}
	return &EventMetrics{published: published}, nil
}

func (e *EventMetrics) EventPublished(ctx context.Context, eventType, result string) {
	e.published.Add(ctx, 1, metric.WithAttributes(
		attribute.String("event_type", eventType),
		attribute.String("result", result),
	))
}

type CommandMetrics struct {
	consumed metric.Int64Counter
	lag      metric.Int64Gauge
}

func NewCommandMetrics(m metric.Meter) (*CommandMetrics, error) {
	consumed, err := m.Int64Counter("tripgo.commands.consumed",
		metric.WithDescription("Number of trip.commands.v1 messages consumed, by result"))
	if err != nil {
		return nil, err
	}
	lag, err := m.Int64Gauge("tripgo.consumer.lag",
		metric.WithDescription("Number of unread messages in trip.commands.v1 (sum over partitions)"))
	if err != nil {
		return nil, err
	}
	return &CommandMetrics{consumed: consumed, lag: lag}, nil
}

func (c *CommandMetrics) CommandConsumed(ctx context.Context, result string) {
	c.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (c *CommandMetrics) DLQDelivered(ctx context.Context) {
	c.CommandConsumed(ctx, "dlq")
}

func (c *CommandMetrics) ConsumerLag(ctx context.Context, lag int64) {
	c.lag.Record(ctx, lag)
}
