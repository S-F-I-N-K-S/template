package tripcommands

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
)

type createTripCommand struct {
	CommandID  uuid.UUID              `json:"command_id"`
	UserID     uuid.UUID              `json:"user_id"`
	DriverID   uuid.UUID              `json:"driver_id"`
	StartPoint domaintrip.Coordinates `json:"start_point"`
	EndPoint   domaintrip.Coordinates `json:"end_point"`
	Price      int64                  `json:"price"`
	IssuedAt   time.Time              `json:"issued_at"`
}

func parseCommand(raw []byte) (createTripCommand, error) {
	var cmd createTripCommand
	if err := json.Unmarshal(raw, &cmd); err != nil {
		return createTripCommand{}, fmt.Errorf("invalid json: %w", err)
	}
	if cmd.CommandID == uuid.Nil {
		return createTripCommand{}, fmt.Errorf("command_id is required")
	}
	return cmd, nil
}
