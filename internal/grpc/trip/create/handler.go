package create

import (
	"context"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	"github.com/S-F-I-N-K-S/template/internal/grpc/grpcerror"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/convert"
	"github.com/S-F-I-N-K-S/template/internal/model"
)

type useCase interface {
	Execute(ctx context.Context, in model.CreateTripInput) (domaintrip.Trip, error)
}

type Handler struct {
	uc  useCase
	log grpcerror.Logger
}

func New(uc useCase, log grpcerror.Logger) *Handler {
	return &Handler{uc: uc, log: log}
}

func (h *Handler) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	userID, err := convert.ParseUUID("user_id", req.GetUserId())
	if err != nil {
		return nil, grpcerror.Status(ctx, h.log, err)
	}
	driverID, err := convert.ParseUUID("driver_id", req.GetDriverId())
	if err != nil {
		return nil, grpcerror.Status(ctx, h.log, err)
	}

	t, err := h.uc.Execute(ctx, model.CreateTripInput{
		UserID:     userID,
		DriverID:   driverID,
		StartPoint: convert.Coordinates(req.GetStartPoint()),
		EndPoint:   convert.Coordinates(req.GetEndPoint()),
		Price:      req.GetPrice(),
	})
	if err != nil {
		return nil, grpcerror.Status(ctx, h.log, err)
	}
	return convert.Trip(t), nil
}
