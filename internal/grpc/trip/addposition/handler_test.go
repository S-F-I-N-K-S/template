package addposition_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	domainposition "github.com/S-F-I-N-K-S/template/internal/domain/position"
	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/addposition"
	"github.com/S-F-I-N-K-S/template/internal/model"
)

type discardLogger struct{}

func (discardLogger) ErrorCtx(context.Context, string, ...any) {}

type stubUseCase struct {
	gotIn model.SavePositionInput
	pos   domainposition.Position
	err   error
}

func (s *stubUseCase) Execute(_ context.Context, in model.SavePositionInput) (domainposition.Position, error) {
	s.gotIn = in
	return s.pos, s.err
}

func TestAddPosition_Success(t *testing.T) {
	tripID := uuid.New()
	recordedAt := time.Date(2026, 10, 27, 12, 30, 0, 0, time.UTC)
	uc := &stubUseCase{pos: domainposition.Position{ID: 1, TripID: tripID, RecordedAt: recordedAt}}
	h := addposition.New(uc, discardLogger{})

	resp, err := h.AddPosition(context.Background(), &tripv1.AddPositionRequest{
		TripId:      tripID.String(),
		Coordinates: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.62},
		RecordedAt:  timestamppb.New(recordedAt),
	})
	if err != nil {
		t.Fatalf("AddPosition() err = %v, want nil", err)
	}
	if resp.GetTripId() != tripID.String() {
		t.Errorf("TripId = %q, want %q", resp.GetTripId(), tripID.String())
	}
	if uc.gotIn.Coordinates != (domaintrip.Coordinates{Latitude: 55.75, Longitude: 37.62}) {
		t.Errorf("Coordinates = %+v", uc.gotIn.Coordinates)
	}
	if !uc.gotIn.RecordedAt.Equal(recordedAt) {
		t.Errorf("RecordedAt = %v, want %v", uc.gotIn.RecordedAt, recordedAt)
	}
}

func TestAddPosition_TripCompleted(t *testing.T) {
	uc := &stubUseCase{err: domaintrip.ErrTripCompleted}
	h := addposition.New(uc, discardLogger{})

	_, err := h.AddPosition(context.Background(), &tripv1.AddPositionRequest{
		TripId:      uuid.NewString(),
		Coordinates: &tripv1.Coordinates{Latitude: 1, Longitude: 1},
	})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("code = %v, want FailedPrecondition", status.Code(err))
	}
}
