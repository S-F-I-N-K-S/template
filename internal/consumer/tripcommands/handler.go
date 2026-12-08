package tripcommands

import (
	"context"
	"errors"
	"fmt"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	"github.com/S-F-I-N-K-S/template/internal/infra/kafka"
	"github.com/S-F-I-N-K-S/template/internal/model"
)

type Handler struct {
	tx     txManager
	cmds   processedCommands
	create createTrip
	m      metrics
	log    logger
}

func NewHandler(tx txManager, cmds processedCommands, create createTrip, m metrics, log logger) *Handler {
	return &Handler{tx: tx, cmds: cmds, create: create, m: m, log: log}
}

func (h *Handler) Handle(ctx context.Context, msg kafka.ConsumedMessage) error {
	cmd, err := parseCommand(msg.Value)
	if err != nil {
		h.m.CommandConsumed(ctx, "invalid")
		h.log.ErrorCtx(ctx, "trip command: invalid message", "err", err)
		return fmt.Errorf("parse create trip command: %w", err)
	}

	var (
		duplicate bool
		createdID string
	)
	txErr := h.tx.Do(ctx, func(ctx context.Context) error {
		tripID, exists, err := h.cmds.Exists(ctx, cmd.CommandID)
		if err != nil {
			return fmt.Errorf("check processed command: %w", err)
		}
		if exists {
			duplicate = true
			createdID = tripID.String()
			return nil
		}

		t, err := h.create.Execute(ctx, model.CreateTripInput{
			UserID:     cmd.UserID,
			DriverID:   cmd.DriverID,
			StartPoint: cmd.StartPoint,
			EndPoint:   cmd.EndPoint,
			Price:      cmd.Price,
		})
		if err != nil {
			return err
		}

		if err := h.cmds.Insert(ctx, cmd.CommandID, t.ID); err != nil {
			return fmt.Errorf("mark command processed: %w", err)
		}

		createdID = t.ID.String()
		return nil
	})
	if txErr != nil {
		result := "error"
		if errors.Is(txErr, domaintrip.ErrDriverBusy) {
			result = "conflict"
		}
		h.m.CommandConsumed(ctx, result)
		h.log.ErrorCtx(ctx, "trip command processing failed",
			"command_id", cmd.CommandID, "driver_id", cmd.DriverID, "err", txErr)
		return fmt.Errorf("process create trip command %s: %w", cmd.CommandID, txErr)
	}

	if duplicate {
		h.m.CommandConsumed(ctx, "duplicate")
		h.log.InfoCtx(ctx, "trip command duplicate, skipping",
			"command_id", cmd.CommandID, "trip_id", createdID)
		return nil
	}

	h.m.CommandConsumed(ctx, "created")
	h.log.InfoCtx(ctx, "trip created from command",
		"command_id", cmd.CommandID, "trip_id", createdID, "driver_id", cmd.DriverID)
	return nil
}
