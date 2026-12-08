package trip_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	domainposition "github.com/S-F-I-N-K-S/template/internal/domain/position"
	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	grpctrip "github.com/S-F-I-N-K-S/template/internal/grpc/trip"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/addposition"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/create"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/finish"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/get"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/listpositions"
	"github.com/S-F-I-N-K-S/template/internal/model"
)

type discardLogger struct{}

func (discardLogger) ErrorCtx(context.Context, string, ...any) {}

type stubCreate struct{}

func (stubCreate) Execute(context.Context, model.CreateTripInput) (domaintrip.Trip, error) {
	return domaintrip.Trip{ID: uuid.New()}, nil
}

type stubGet struct{}

func (stubGet) Execute(context.Context, uuid.UUID) (domaintrip.Trip, error) {
	return domaintrip.Trip{ID: uuid.New()}, nil
}

type stubFinish struct{}

func (stubFinish) Execute(context.Context, uuid.UUID) (domaintrip.Trip, error) {
	return domaintrip.Trip{ID: uuid.New(), Status: domaintrip.StatusCompleted}, nil
}

type stubAddPosition struct{}

func (stubAddPosition) Execute(context.Context, model.SavePositionInput) (domainposition.Position, error) {
	return domainposition.Position{ID: 1}, nil
}

type stubListPositions struct{}

func (stubListPositions) Execute(context.Context, uuid.UUID) ([]domainposition.Position, error) {
	return nil, nil
}

func TestServer_ImplementsInterface(t *testing.T) {
	var _ tripv1.TripServiceServer = (*grpctrip.Server)(nil)

	s := grpctrip.NewServer(
		create.New(stubCreate{}, discardLogger{}),
		get.New(stubGet{}, discardLogger{}),
		finish.New(stubFinish{}, discardLogger{}),
		addposition.New(stubAddPosition{}, discardLogger{}),
		listpositions.New(stubListPositions{}, discardLogger{}),
	)

	ctx := context.Background()
	tripID := uuid.NewString()

	if _, err := s.CreateTrip(ctx, &tripv1.CreateTripRequest{
		UserId: uuid.NewString(), DriverId: uuid.NewString(),
	}); err != nil {
		t.Errorf("CreateTrip: %v", err)
	}
	if _, err := s.GetTrip(ctx, &tripv1.GetTripRequest{TripId: tripID}); err != nil {
		t.Errorf("GetTrip: %v", err)
	}
	if _, err := s.FinishTrip(ctx, &tripv1.FinishTripRequest{TripId: tripID}); err != nil {
		t.Errorf("FinishTrip: %v", err)
	}
	if _, err := s.AddPosition(ctx, &tripv1.AddPositionRequest{
		TripId: tripID, Coordinates: &tripv1.Coordinates{Latitude: 1, Longitude: 1},
	}); err != nil {
		t.Errorf("AddPosition: %v", err)
	}
	if _, err := s.ListPositions(ctx, &tripv1.ListPositionsRequest{TripId: tripID}); err != nil {
		t.Errorf("ListPositions: %v", err)
	}
}
