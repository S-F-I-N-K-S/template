package processedcommand

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/S-F-I-N-K-S/template/internal/infra/transaction"
)

var sq = squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)

type Repository struct {
	pool         *pgxpool.Pool
	queryTimeout time.Duration
}

func NewRepository(pool *pgxpool.Pool, queryTimeout time.Duration) *Repository {
	return &Repository{pool: pool, queryTimeout: queryTimeout}
}

func (r *Repository) Exists(ctx context.Context, commandID uuid.UUID) (tripID uuid.UUID, ok bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	q := transaction.QuerierFromContext(ctx, r.pool)

	query, args, err := sq.Select("trip_id").
		From("processed_commands").
		Where(squirrel.Eq{"command_id": commandID}).
		ToSql()
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("build select processed_commands query: %w", err)
	}

	err = q.QueryRow(ctx, query, args...).Scan(&tripID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, false, nil
	case err != nil:
		return uuid.Nil, false, fmt.Errorf("select processed_commands: %w", err)
	default:
		return tripID, true, nil
	}
}

func (r *Repository) Insert(ctx context.Context, commandID, tripID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	q := transaction.QuerierFromContext(ctx, r.pool)

	query, args, err := sq.Insert("processed_commands").
		Columns("command_id", "trip_id").
		Values(commandID, tripID).
		ToSql()
	if err != nil {
		return fmt.Errorf("build insert processed_commands query: %w", err)
	}

	if _, err := q.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("insert processed_commands: %w", err)
	}
	return nil
}
