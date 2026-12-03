package grpcerror

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
)

var codeByError = []struct {
	err  error
	code codes.Code
}{
	{domaintrip.ErrTripNotFound, codes.NotFound},
	{domaintrip.ErrTripCompleted, codes.FailedPrecondition},
	{domaintrip.ErrDriverBusy, codes.AlreadyExists},
}

type Logger interface {
	ErrorCtx(ctx context.Context, msg string, args ...any)
}

func Status(ctx context.Context, log Logger, err error) error {
	if err == nil {
		return nil
	}

	var ve *domaintrip.ValidationError
	if errors.As(err, &ve) {
		return status.Error(codes.InvalidArgument, ve.Field+": "+ve.Reason)
	}

	for _, m := range codeByError {
		if errors.Is(err, m.err) {
			return status.Error(m.code, m.err.Error())
		}
	}

	log.ErrorCtx(ctx, "unhandled domain error", "err", err)
	return status.Error(codes.Internal, "internal error")
}
