package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc/codes"
)

type GRPCInstruments struct {
	Duration metric.Float64Histogram
	Active   metric.Int64UpDownCounter
	Requests metric.Int64Counter
}

func NewGRPCInstruments(m metric.Meter) (*GRPCInstruments, error) {
	duration, err := m.Float64Histogram("grpc.server.request.duration",
		metric.WithDescription("gRPC request duration in seconds"),
		metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	active, err := m.Int64UpDownCounter("grpc.server.active_requests",
		metric.WithDescription("Number of in-flight gRPC requests"))
	if err != nil {
		return nil, err
	}
	requests, err := m.Int64Counter("grpc.server.requests",
		metric.WithDescription("Total number of gRPC requests"))
	if err != nil {
		return nil, err
	}
	return &GRPCInstruments{Duration: duration, Active: active, Requests: requests}, nil
}

func (g *GRPCInstruments) ActiveAdd(ctx context.Context, v int64, method string) {
	g.Active.Add(ctx, v, metric.WithAttributes(attribute.String("rpc.method", method)))
}

func (g *GRPCInstruments) RecordDuration(ctx context.Context, seconds float64, method string, code codes.Code) {
	g.Duration.Record(ctx, seconds, metric.WithAttributes(
		attribute.String("rpc.method", method),
		attribute.String("rpc.grpc.status_code", code.String()),
	))
}

func (g *GRPCInstruments) CountRequest(ctx context.Context, method string, code codes.Code) {
	g.Requests.Add(ctx, 1, metric.WithAttributes(
		attribute.String("rpc.method", method),
		attribute.String("rpc.grpc.status_code", code.String()),
	))
}
