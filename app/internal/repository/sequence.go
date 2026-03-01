package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// SequenceRepo handles the sequences table.
type SequenceRepo struct {
	pool *pgxpool.Pool
}

// NewSequenceRepo creates a SequenceRepo.
func NewSequenceRepo(pool *pgxpool.Pool) *SequenceRepo {
	return &SequenceRepo{pool: pool}
}

// GetNextValue atomically increments the sequence and returns the new value.
// If the sequence does not exist, it is created starting at 1.
func (r *SequenceRepo) GetNextValue(ctx context.Context, schema, clientPrefix, identifier string) (int64, error) {
	q := fmt.Sprintf(`
		INSERT INTO %s.sequences (identifier, client_prefix, value, created_at, last_modified)
		VALUES ($1, $2, 1, now(), now())
		ON CONFLICT (identifier, client_prefix) DO UPDATE
		SET value = sequences.value + 1, last_modified = now()
		RETURNING value
	`, schema)

	var v int64
	err := r.pool.QueryRow(ctx, q, identifier, clientPrefix).Scan(&v)
	if err != nil {
		return 0, fmt.Errorf("sequence.GetNextValue: %w", err)
	}
	return v, nil
}

// Get retrieves the current sequence value without incrementing.
func (r *SequenceRepo) Get(ctx context.Context, schema, clientPrefix, identifier string) (*domain.Sequence, error) {
	q := fmt.Sprintf(`
		SELECT identifier, client_prefix, value, created_at, last_modified
		FROM %s.sequences
		WHERE identifier = $1 AND client_prefix = $2
	`, schema)

	s := &domain.Sequence{}
	err := r.pool.QueryRow(ctx, q, identifier, clientPrefix).Scan(
		&s.Identifier, &s.ClientPrefix, &s.Value, &s.CreatedAt, &s.LastModified,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("sequence.Get: %w", err)
	}
	return s, nil
}

// Reset sets the sequence value to the given value.
func (r *SequenceRepo) Reset(ctx context.Context, schema, clientPrefix, identifier string, value int64) error {
	q := fmt.Sprintf(`
		UPDATE %s.sequences SET value=$1, last_modified=$2
		WHERE identifier=$3 AND client_prefix=$4
	`, schema)
	ct, err := r.pool.Exec(ctx, q, value, time.Now().UTC(), identifier, clientPrefix)
	if err != nil {
		return fmt.Errorf("sequence.Reset: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a sequence.
func (r *SequenceRepo) Delete(ctx context.Context, schema, clientPrefix, identifier string) error {
	q := fmt.Sprintf(`DELETE FROM %s.sequences WHERE identifier=$1 AND client_prefix=$2`, schema)
	ct, err := r.pool.Exec(ctx, q, identifier, clientPrefix)
	if err != nil {
		return fmt.Errorf("sequence.Delete: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
