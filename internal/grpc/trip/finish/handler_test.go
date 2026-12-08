package finish_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/finish"
)

type discardLogger struct{}

func (discardLogger) ErrorCtx(context.Context, string, ...any) {}

type stubUseCase struct {
	trip domaintrip.Trip
	err  error
}

func (s *stubUseCase) Execute(_ context.Context, _ uuid.UUID) (domaintrip.Trip, error) {
	return s.trip, s.err
}

func TestFinishTrip_Success(t *testing.T) {
	id := uuid.New()
	uc := &stubUseCase{trip: domaintrip.Trip{ID: id, Status: domaintrip.StatusCompleted}}
	h := finish.New(uc, discardLogger{})

	resp, err := h.FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: id.String()})
	if err != nil {
		t.Fatalf("FinishTrip() err = %v, want nil", err)
	}
	if resp.GetStatus() != tripv1.TripStatus_TRIP_STATUS_COMPLETED {
		t.Errorf("Status = %v, want COMPLETED", resp.GetStatus())
	}
}

func TestFinishTrip_AlreadyCompleted(t *testing.T) {
	uc := &stubUseCase{err: domaintrip.ErrTripCompleted}
	h := finish.New(uc, discardLogger{})

	_, err := h.FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: uuid.NewString()})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("code = %v, want FailedPrecondition", status.Code(err))
	}
}
