package listpositions

import (
	"context"

	"github.com/google/uuid"

	domainposition "github.com/S-F-I-N-K-S/template/internal/domain/position"
	tripv1 "github.com/S-F-I-N-K-S/template/internal/generated/trip/v1"
	"github.com/S-F-I-N-K-S/template/internal/grpc/grpcerror"
	"github.com/S-F-I-N-K-S/template/internal/grpc/trip/convert"
)

type useCase interface {
	Execute(ctx context.Context, tripID uuid.UUID) ([]domainposition.Position, error)
}

type Handler struct {
	uc  useCase
	log grpcerror.Logger
}

func New(uc useCase, log grpcerror.Logger) *Handler {
	return &Handler{uc: uc, log: log}
}

func (h *Handler) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	tripID, err := convert.ParseUUID("trip_id", req.GetTripId())
	if err != nil {
		return nil, grpcerror.Status(ctx, h.log, err)
	}

	positions, err := h.uc.Execute(ctx, tripID)
	if err != nil {
		return nil, grpcerror.Status(ctx, h.log, err)
	}

	positions = filter(positions, req)

	resp := &tripv1.ListPositionsResponse{Positions: make([]*tripv1.Position, 0, len(positions))}
	for _, p := range positions {
		resp.Positions = append(resp.Positions, convert.Position(p))
	}
	return resp, nil
}

func filter(positions []domainposition.Position, req *tripv1.ListPositionsRequest) []domainposition.Position {
	from, to := req.GetFrom(), req.GetTo()
	if from != nil || to != nil {
		filtered := positions[:0:0] //nolint:gocritic // явный новый слайс, чтобы не переиспользовать backing array
		for _, p := range positions {
			if from != nil && p.RecordedAt.Before(from.AsTime()) {
				continue
			}
			if to != nil && p.RecordedAt.After(to.AsTime()) {
				continue
			}
			filtered = append(filtered, p)
		}
		positions = filtered
	}

	if limit := req.GetLimit(); limit > 0 && int(limit) < len(positions) {
		positions = positions[:limit]
	}
	return positions
}
