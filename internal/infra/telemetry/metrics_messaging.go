package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type MessagingMetrics struct {
	publishDuration metric.Float64Histogram
}

func NewMessagingMetrics(m metric.Meter) (*MessagingMetrics, error) {
	publishDuration, err := m.Float64Histogram("messaging.publish.duration",
		metric.WithDescription("Time spent publishing a message to a topic"),
		metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	return &MessagingMetrics{publishDuration: publishDuration}, nil
}

func (m *MessagingMetrics) RecordPublishDuration(ctx context.Context, seconds float64, destination string) {
	m.publishDuration.Record(ctx, seconds, metric.WithAttributes(
		attribute.String("messaging.destination.name", destination),
	))
}
