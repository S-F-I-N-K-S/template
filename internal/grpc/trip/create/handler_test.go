package create_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/create"
	"github.com/S-F-I-N-K-S/template/internal/model"
)

type discardLogger struct{}

func (discardLogger) ErrorCtx(context.Context, string, ...any) {}

type stubUseCase struct {
	gotIn model.CreateTripInput
	trip  domaintrip.Trip
	err   error
}

func (s *stubUseCase) Execute(_ context.Context, in model.CreateTripInput) (domaintrip.Trip, error) {
	s.gotIn = in
	return s.trip, s.err
}

func sampleTrip() domaintrip.Trip {
	return domaintrip.Trip{
		ID:         uuid.New(),
		UserID:     uuid.New(),
		DriverID:   uuid.New(),
		StartPoint: domaintrip.Coordinates{Latitude: 55.75, Longitude: 37.62},
		EndPoint:   domaintrip.Coordinates{Latitude: 59.94, Longitude: 30.31},
		Price:      1450,
		Status:     domaintrip.StatusActive,
		StartedAt:  time.Date(2026, 10, 27, 12, 0, 0, 0, time.UTC),
	}
}

func TestCreateTrip_Success(t *testing.T) {
	trip := sampleTrip()
	uc := &stubUseCase{trip: trip}
	h := create.New(uc, discardLogger{})

	resp, err := h.CreateTrip(context.Background(), &tripv1.CreateTripRequest{
		UserId:     trip.UserID.String(),
		DriverId:   trip.DriverID.String(),
		StartPoint: &tripv1.Coordinates{Latitude: 55.75, Longitude: 37.62},
		EndPoint:   &tripv1.Coordinates{Latitude: 59.94, Longitude: 30.31},
		Price:      1450,
	})
	if err != nil {
		t.Fatalf("CreateTrip() err = %v, want nil", err)
	}
	if resp.GetId() != trip.ID.String() {
		t.Errorf("Id = %q, want %q", resp.GetId(), trip.ID.String())
	}
	if uc.gotIn.UserID != trip.UserID || uc.gotIn.DriverID != trip.DriverID {
		t.Errorf("usecase got wrong input: %+v", uc.gotIn)
	}
}

func TestCreateTrip_InvalidUserID(t *testing.T) {
	uc := &stubUseCase{}
	h := create.New(uc, discardLogger{})

	_, err := h.CreateTrip(context.Background(), &tripv1.CreateTripRequest{
		UserId:   "not-a-uuid",
		DriverId: uuid.NewString(),
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v, want InvalidArgument", status.Code(err))
	}
}

func TestCreateTrip_DriverBusy(t *testing.T) {
	uc := &stubUseCase{err: errors.Join(errors.New("create trip"), domaintrip.ErrDriverBusy)}
	h := create.New(uc, discardLogger{})

	_, err := h.CreateTrip(context.Background(), &tripv1.CreateTripRequest{
		UserId:   uuid.NewString(),
		DriverId: uuid.NewString(),
	})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("code = %v, want AlreadyExists", status.Code(err))
	}
}
