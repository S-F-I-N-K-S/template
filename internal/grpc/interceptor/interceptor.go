package interceptor

import (
	"context"
	"runtime/debug"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Logger interface {
	InfoCtx(ctx context.Context, msg string, args ...any)
	ErrorCtx(ctx context.Context, msg string, args ...any)
}

type Instruments interface {
	ActiveAdd(ctx context.Context, delta int64, method string)
	RecordDuration(ctx context.Context, seconds float64, method string, code codes.Code)
	CountRequest(ctx context.Context, method string, code codes.Code)
}

func Recover(log Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		defer func() {
			if p := recover(); p != nil {
				log.ErrorCtx(ctx, "grpc panic recovered",
					"method", info.FullMethod, "panic", p, "stack", string(debug.Stack()))
				err = status.Error(codes.Internal, "internal error")
			}
		}()
		return handler(ctx, req)
	}
}

func Logging(log Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		resp, err := handler(ctx, req)

		fields := []any{
			"method", info.FullMethod,
			"code", status.Code(err).String(),
			"duration_ms", time.Since(start).Milliseconds(),
		}
		if status.Code(err) == codes.Internal || status.Code(err) == codes.Unknown {
			fields = append(fields, "err", err)
			log.ErrorCtx(ctx, "grpc request", fields...)
		} else {
			log.InfoCtx(ctx, "grpc request", fields...)
		}
		return resp, err
	}
}

func Metrics(in Instruments) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := time.Now()
		in.ActiveAdd(ctx, 1, info.FullMethod)
		defer func() {
			in.ActiveAdd(ctx, -1, info.FullMethod)
		}()

		resp, err := handler(ctx, req)

		code := status.Code(err)
		in.RecordDuration(ctx, time.Since(start).Seconds(), info.FullMethod, code)
		in.CountRequest(ctx, info.FullMethod, code)
		return resp, err
	}
}
