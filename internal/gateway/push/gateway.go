package push

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	grpccodes "google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pushv1 "github.com/S-F-I-N-K-S/template/internal/generated/push/v1"
)

var (
	ErrUnavailable = errors.New("push service unavailable")
	ErrRejected    = errors.New("push service rejected request")
)

type logger interface {
	ErrorCtx(ctx context.Context, msg string, args ...any)
}

type metrics interface {
	PushRequested(ctx context.Context, result string)
}

type Gateway struct {
	client         pushv1.PushServiceClient
	requestTimeout time.Duration
	tracer         trace.Tracer
	m              metrics
	log            logger
}

func New(client pushv1.PushServiceClient, requestTimeout time.Duration, tracer trace.Tracer, m metrics, log logger) *Gateway {
	if tracer == nil {
		tracer = noop.NewTracerProvider().Tracer("push")
	}
	return &Gateway{client: client, requestTimeout: requestTimeout, tracer: tracer, m: m, log: log}
}

func (g *Gateway) RequestPosition(ctx context.Context, driverID, tripID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, g.requestTimeout)
	defer cancel()

	ctx, span := g.tracer.Start(ctx, "push.request_position", trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()
	span.SetAttributes(
		attribute.String("push.recipient_id", driverID.String()),
		attribute.String("push.trip_id", tripID.String()),
	)

	err := g.doRequest(ctx, driverID, tripID)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return err
}

func (g *Gateway) doRequest(ctx context.Context, driverID, tripID uuid.UUID) error {
	_, err := g.client.SendPush(ctx, &pushv1.SendPushRequest{
		RequestId:   uuid.NewString(),
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data:        map[string]string{"trip_id": tripID.String()},
	})
	if err == nil {
		g.m.PushRequested(ctx, "success")
		return nil
	}

	code := status.Code(err)
	switch code {
	case grpccodes.Unavailable:
		g.m.PushRequested(ctx, "unavailable")
		g.log.ErrorCtx(ctx, "push service unavailable", "driver_id", driverID, "trip_id", tripID, "err", err)
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	case grpccodes.DeadlineExceeded:
		g.m.PushRequested(ctx, "deadline_exceeded")
		g.log.ErrorCtx(ctx, "push service call timed out", "driver_id", driverID, "trip_id", tripID, "err", err)
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	case grpccodes.ResourceExhausted:
		g.m.PushRequested(ctx, "resource_exhausted")
		g.log.ErrorCtx(ctx, "push service resource exhausted", "driver_id", driverID, "trip_id", tripID, "err", err)
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	default:
		g.m.PushRequested(ctx, "rejected")
		g.log.ErrorCtx(ctx, "push service rejected request", "driver_id", driverID, "trip_id", tripID, "err", err)
		return fmt.Errorf("%w: %w", ErrRejected, err)
	}
}
