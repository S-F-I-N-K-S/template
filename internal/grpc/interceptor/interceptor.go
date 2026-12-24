package interceptor

import (
	"context"
	"runtime/debug"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Logger interface {
	InfoCtx(ctx context.Context, msg string, args ...any)
	ErrorCtx(ctx context.Context, msg string, args ...any)
}

type ServerInstruments interface {
	ActiveAdd(ctx context.Context, delta int64, method string)
	RecordServerDuration(ctx context.Context, seconds float64, method string, code codes.Code)
}

type ClientInstruments interface {
	RecordClientDuration(ctx context.Context, seconds float64, method string, code codes.Code)
}

func methodName(fullMethod string) string {
	return strings.TrimPrefix(fullMethod, "/")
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

func Metrics(in ServerInstruments) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		method := methodName(info.FullMethod)

		start := time.Now()
		in.ActiveAdd(ctx, 1, method)
		defer func() {
			in.ActiveAdd(ctx, -1, method)
		}()

		resp, err := handler(ctx, req)

		in.RecordServerDuration(ctx, time.Since(start).Seconds(), method, status.Code(err))
		return resp, err
	}
}

func ClientMetrics(in ClientInstruments) grpc.UnaryClientInterceptor {
	return func(ctx context.Context, fullMethod string, req, reply any, cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker, opts ...grpc.CallOption,
	) error {
		start := time.Now()
		err := invoker(ctx, fullMethod, req, reply, cc, opts...)
		in.RecordClientDuration(ctx, time.Since(start).Seconds(), methodName(fullMethod), status.Code(err))
		return err
	}
}
