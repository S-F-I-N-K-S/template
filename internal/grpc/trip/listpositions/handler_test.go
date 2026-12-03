package listpositions_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	domainposition "github.com/S-F-I-N-K-S/template/internal/domain/position"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/listpositions"
)

type discardLogger struct{}

func (discardLogger) ErrorCtx(context.Context, string, ...any) {}

type stubUseCase struct {
	positions []domainposition.Position
}

func (s *stubUseCase) Execute(context.Context, uuid.UUID) ([]domainposition.Position, error) {
	return s.positions, nil
}

func at(min int) time.Time {
	return time.Date(2026, 10, 27, 12, min, 0, 0, time.UTC)
}

func TestListPositions_NoFilter(t *testing.T) {
	tripID := uuid.New()
	uc := &stubUseCase{positions: []domainposition.Position{
		{ID: 1, TripID: tripID, RecordedAt: at(0)},
		{ID: 2, TripID: tripID, RecordedAt: at(5)},
		{ID: 3, TripID: tripID, RecordedAt: at(10)},
	}}
	h := listpositions.New(uc, discardLogger{})

	resp, err := h.ListPositions(context.Background(), &tripv1.ListPositionsRequest{TripId: tripID.String()})
	if err != nil {
		t.Fatalf("ListPositions() err = %v, want nil", err)
	}
	if len(resp.GetPositions()) != 3 {
		t.Fatalf("got %d positions, want 3", len(resp.GetPositions()))
	}
}

func TestListPositions_FromTo(t *testing.T) {
	tripID := uuid.New()
	uc := &stubUseCase{positions: []domainposition.Position{
		{ID: 1, TripID: tripID, RecordedAt: at(0)},
		{ID: 2, TripID: tripID, RecordedAt: at(5)},
		{ID: 3, TripID: tripID, RecordedAt: at(10)},
	}}
	h := listpositions.New(uc, discardLogger{})

	resp, err := h.ListPositions(context.Background(), &tripv1.ListPositionsRequest{
		TripId: tripID.String(),
		From:   timestamppb.New(at(1)),
		To:     timestamppb.New(at(8)),
	})
	if err != nil {
		t.Fatalf("ListPositions() err = %v, want nil", err)
	}
	if len(resp.GetPositions()) != 1 || resp.GetPositions()[0].GetId() != 2 {
		t.Fatalf("got %+v, want only position 2", resp.GetPositions())
	}
}

func TestListPositions_Limit(t *testing.T) {
	tripID := uuid.New()
	uc := &stubUseCase{positions: []domainposition.Position{
		{ID: 1, TripID: tripID, RecordedAt: at(0)},
		{ID: 2, TripID: tripID, RecordedAt: at(5)},
		{ID: 3, TripID: tripID, RecordedAt: at(10)},
	}}
	h := listpositions.New(uc, discardLogger{})

	resp, err := h.ListPositions(context.Background(), &tripv1.ListPositionsRequest{
		TripId: tripID.String(),
		Limit:  2,
	})
	if err != nil {
		t.Fatalf("ListPositions() err = %v, want nil", err)
	}
	if len(resp.GetPositions()) != 2 {
		t.Fatalf("got %d positions, want 2", len(resp.GetPositions()))
	}
}
