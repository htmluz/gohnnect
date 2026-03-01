package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// ClientRepo handles read access to the client (tenant) table.
type ClientRepo struct {
	pool *pgxpool.Pool
}

// NewClientRepo creates a ClientRepo.
func NewClientRepo(pool *pgxpool.Pool) *ClientRepo {
	return &ClientRepo{pool: pool}
}

// GetByURLPrefix retrieves a client by its URL prefix.
func (r *ClientRepo) GetByURLPrefix(ctx context.Context, schema, urlPrefix string) (*domain.Client, error) {
	q := fmt.Sprintf(`
		SELECT url_prefix, active, platform, cut_date
		FROM %s.client
		WHERE url_prefix = $1
	`, schema)

	c := &domain.Client{}
	err := r.pool.QueryRow(ctx, q, urlPrefix).Scan(
		&c.URLPrefix, &c.Active, &c.Platform, &c.CutDate,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("client.GetByURLPrefix: %w", err)
	}
	return c, nil
}

// IsEligibleForScheduling returns true if the client is active, has platform=S,
// and their cut_date is in the past.
func (r *ClientRepo) IsEligibleForScheduling(ctx context.Context, schema, urlPrefix string) (bool, error) {
	c, err := r.GetByURLPrefix(ctx, schema, urlPrefix)
	if err != nil {
		return false, err
	}
	if c.Active != "S" || c.Platform != "S" {
		return false, nil
	}
	return c.CutDate.Before(time.Now()), nil
}
