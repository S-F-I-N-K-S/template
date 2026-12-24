package grpcerror_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	"github.com/S-F-I-N-K-S/template/internal/grpc/grpcerror"
)

type discardLogger struct{}

func (discardLogger) ErrorCtx(context.Context, string, ...any) {}

func TestStatus(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{"nil", nil, codes.OK},
		{"not found", domaintrip.ErrTripNotFound, codes.NotFound},
		{"completed", domaintrip.ErrTripCompleted, codes.FailedPrecondition},
		{"driver busy", domaintrip.ErrDriverBusy, codes.AlreadyExists},
		{"validation", &domaintrip.ValidationError{Field: "price", Reason: "must be positive"}, codes.InvalidArgument},
		{"unknown", errors.New("boom"), codes.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := grpcerror.Status(context.Background(), discardLogger{}, tt.err)
			if tt.err == nil {
				if err != nil {
					t.Fatalf("Status(nil) = %v, want nil", err)
				}
				return
			}
			if got := status.Code(err); got != tt.code {
				t.Errorf("code = %v, want %v", got, tt.code)
			}
		})
	}
}

func TestStatus_WrappedError(t *testing.T) {
	wrapped := errors.Join(errors.New("tx failed"), domaintrip.ErrDriverBusy)
	err := grpcerror.Status(context.Background(), discardLogger{}, wrapped)
	if got := status.Code(err); got != codes.AlreadyExists {
		t.Errorf("code = %v, want AlreadyExists", got)
	}
}

func TestStatus_InternalDoesNotLeakDetails(t *testing.T) {
	err := grpcerror.Status(context.Background(), discardLogger{}, errors.New("db connection string: secret"))
	if status.Convert(err).Message() == "db connection string: secret" {
		t.Error("internal error message leaked to the client")
	}
}
