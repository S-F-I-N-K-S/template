//go:generate go tool mockgen -source ${GOFILE} -destination mocks_test.go -package ${GOPACKAGE}_test
package tripcommands

import (
	"context"

	"github.com/google/uuid"

	domaintrip "github.com/S-F-I-N-K-S/template/internal/domain/trip"
	"github.com/S-F-I-N-K-S/template/internal/model"
)

type (
	txManager interface {
		Do(ctx context.Context, fn func(ctx context.Context) error) error
	}

	processedCommands interface {
		Exists(ctx context.Context, commandID uuid.UUID) (tripID uuid.UUID, ok bool, err error)
		Insert(ctx context.Context, commandID, tripID uuid.UUID) error
	}

	createTrip interface {
		Execute(ctx context.Context, in model.CreateTripInput) (domaintrip.Trip, error)
	}
	metrics interface {
		CommandConsumed(ctx context.Context, result string)
	}
	logger interface {
		InfoCtx(ctx context.Context, msg string, args ...any)
		ErrorCtx(ctx context.Context, msg string, args ...any)
	}
)
