package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type PushMetrics struct {
	requested metric.Int64Counter
}

func NewPushMetrics(m metric.Meter) (*PushMetrics, error) {
	requested, err := m.Int64Counter("tripgo.push.requested",
		metric.WithDescription("Number of outgoing push requests, by result"))
	if err != nil {
		return nil, err
	}
	return &PushMetrics{requested: requested}, nil
}

func (p *PushMetrics) PushRequested(ctx context.Context, result string) {
	p.requested.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}
