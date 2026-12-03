package get_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/get"
)

type discardLogger struct{}

func (discardLogger) ErrorCtx(context.Context, string, ...any) {}

type stubUseCase struct {
	gotID uuid.UUID
	trip  domaintrip.Trip
	err   error
}

func (s *stubUseCase) Execute(_ context.Context, id uuid.UUID) (domaintrip.Trip, error) {
	s.gotID = id
	return s.trip, s.err
}

func TestGetTrip_Success(t *testing.T) {
	id := uuid.New()
	uc := &stubUseCase{trip: domaintrip.Trip{ID: id, Status: domaintrip.StatusActive}}
	h := get.New(uc, discardLogger{})

	resp, err := h.GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: id.String()})
	if err != nil {
		t.Fatalf("GetTrip() err = %v, want nil", err)
	}
	if resp.GetId() != id.String() {
		t.Errorf("Id = %q, want %q", resp.GetId(), id.String())
	}
	if uc.gotID != id {
		t.Errorf("usecase got id %v, want %v", uc.gotID, id)
	}
}

func TestGetTrip_NotFound(t *testing.T) {
	uc := &stubUseCase{err: domaintrip.ErrTripNotFound}
	h := get.New(uc, discardLogger{})

	_, err := h.GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: uuid.NewString()})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code = %v, want NotFound", status.Code(err))
	}
}

func TestGetTrip_InvalidID(t *testing.T) {
	uc := &stubUseCase{}
	h := get.New(uc, discardLogger{})

	_, err := h.GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: ""})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want InvalidArgument", status.Code(err))
	}
}
