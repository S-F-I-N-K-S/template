package finish

import (
	"context"

	"github.com/google/uuid"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	"github.com/S-F-I-N-K-S/template/internal/grpc/grpcerror"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/convert"
)

type useCase interface {
	Execute(ctx context.Context, id uuid.UUID) (domaintrip.Trip, error)
}

type Handler struct {
	uc  useCase
	log grpcerror.Logger
}

func New(uc useCase, log grpcerror.Logger) *Handler {
	return &Handler{uc: uc, log: log}
}

func (h *Handler) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	id, err := convert.ParseUUID("trip_id", req.GetTripId())
	if err != nil {
		return nil, grpcerror.Status(ctx, h.log, err)
	}

	t, err := h.uc.Execute(ctx, id)
	if err != nil {
		return nil, grpcerror.Status(ctx, h.log, err)
	}
	return convert.Trip(t), nil
}
