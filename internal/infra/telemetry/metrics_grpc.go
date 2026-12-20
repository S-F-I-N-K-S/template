package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc/codes"
)

type GRPCInstruments struct {
	ServerDuration metric.Float64Histogram
	ClientDuration metric.Float64Histogram
	Active         metric.Int64UpDownCounter
}

func NewGRPCInstruments(m metric.Meter) (*GRPCInstruments, error) {
	serverDuration, err := m.Float64Histogram("rpc.server.duration",
		metric.WithDescription("Duration of an incoming gRPC call"),
		metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	clientDuration, err := m.Float64Histogram("rpc.client.duration",
		metric.WithDescription("Duration of an outgoing gRPC call"),
		metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	active, err := m.Int64UpDownCounter("rpc.server.active_requests",
		metric.WithDescription("Number of in-flight incoming gRPC requests"))
	if err != nil {
		return nil, err
	}
	return &GRPCInstruments{ServerDuration: serverDuration, ClientDuration: clientDuration, Active: active}, nil
}

func (g *GRPCInstruments) ActiveAdd(ctx context.Context, v int64, method string) {
	g.Active.Add(ctx, v, metric.WithAttributes(attribute.String("rpc.method", method)))
}

func (g *GRPCInstruments) RecordServerDuration(ctx context.Context, seconds float64, method string, code codes.Code) {
	g.ServerDuration.Record(ctx, seconds, metric.WithAttributes(
		attribute.String("rpc.method", method),
		attribute.Int("rpc.grpc.status_code", int(code)),
	))
}

func (g *GRPCInstruments) RecordClientDuration(ctx context.Context, seconds float64, method string, code codes.Code) {
	g.ClientDuration.Record(ctx, seconds, metric.WithAttributes(
		attribute.String("rpc.method", method),
		attribute.Int("rpc.grpc.status_code", int(code)),
	))
}
