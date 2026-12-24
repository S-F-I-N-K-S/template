package addposition

import (
	"context"
	"time"

	domainposition "github.com/S-F-I-N-K-S/template/internal/domain/position"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	"github.com/S-F-I-N-K-S/template/internal/grpc/grpcerror"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/convert"
	"github.com/S-F-I-N-K-S/template/internal/model"
)

type useCase interface {
	Execute(ctx context.Context, in model.SavePositionInput) (domainposition.Position, error)
}

type Handler struct {
	uc  useCase
	log grpcerror.Logger
}

func New(uc useCase, log grpcerror.Logger) *Handler {
	return &Handler{uc: uc, log: log}
}

func (h *Handler) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	tripID, err := convert.ParseUUID("trip_id", req.GetTripId())
	if err != nil {
		return nil, grpcerror.Status(ctx, h.log, err)
	}

	var recordedAt time.Time
	if ts := req.GetRecordedAt(); ts != nil {
		recordedAt = ts.AsTime()
	}

	p, err := h.uc.Execute(ctx, model.SavePositionInput{
		TripID:      tripID,
		Coordinates: convert.Coordinates(req.GetCoordinates()),
		RecordedAt:  recordedAt,
	})
	if err != nil {
		return nil, grpcerror.Status(ctx, h.log, err)
	}
	return convert.Position(p), nil
}
