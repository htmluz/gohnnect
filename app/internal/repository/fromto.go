package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// FromToRepo handles CRUD for the fromto table.
// Note: collection is always stored UPPERCASE.
// The `from` key is stored as-is in the DB; Base64 encoding is handled in the HTTP layer only.
type FromToRepo struct {
	pool *pgxpool.Pool
}

// NewFromToRepo creates a FromToRepo.
func NewFromToRepo(pool *pgxpool.Pool) *FromToRepo {
	return &FromToRepo{pool: pool}
}

// Create inserts a new fromto mapping.
func (r *FromToRepo) Create(ctx context.Context, schema string, ft *domain.FromTo) error {
	now := time.Now().UTC()
	ft.CreatedAt = now
	ft.LastModified = now
	ft.Collection = strings.ToUpper(ft.Collection)

	q := fmt.Sprintf(`
		INSERT INTO %s.fromto
			(collection, from_value, to_value, client_prefix, created_at, last_modified, last_modified_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, schema)

	_, err := r.pool.Exec(ctx, q,
		ft.Collection, ft.From, ft.To, ft.ClientPrefix,
		ft.CreatedAt, ft.LastModified, ft.LastModifiedBy,
	)
	if err != nil {
		return fmt.Errorf("fromto.Create: %w", err)
	}
	return nil
}

// GetByFromAndCollection retrieves a single fromto entry.
func (r *FromToRepo) GetByFromAndCollection(ctx context.Context, schema, clientPrefix, collection, from string) (*domain.FromTo, error) {
	q := fmt.Sprintf(`
		SELECT collection, from_value, to_value, client_prefix, created_at, last_modified, last_modified_by
		FROM %s.fromto
		WHERE client_prefix = $1 AND collection = $2 AND from_value = $3
	`, schema)

	ft := &domain.FromTo{}
	err := r.pool.QueryRow(ctx, q, clientPrefix, strings.ToUpper(collection), from).Scan(
		&ft.Collection, &ft.From, &ft.To, &ft.ClientPrefix,
		&ft.CreatedAt, &ft.LastModified, &ft.LastModifiedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("fromto.GetByFromAndCollection: %w", err)
	}
	return ft, nil
}

// ListByCollection returns all fromto entries for a collection.
func (r *FromToRepo) ListByCollection(ctx context.Context, schema, clientPrefix, collection string) ([]domain.FromTo, error) {
	q := fmt.Sprintf(`
		SELECT collection, from_value, to_value, client_prefix, created_at, last_modified, last_modified_by
		FROM %s.fromto
		WHERE client_prefix = $1 AND collection = $2
		ORDER BY from_value
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix, strings.ToUpper(collection))
	if err != nil {
		return nil, fmt.Errorf("fromto.ListByCollection: %w", err)
	}
	defer rows.Close()

	var result []domain.FromTo
	for rows.Next() {
		var ft domain.FromTo
		if err := rows.Scan(
			&ft.Collection, &ft.From, &ft.To, &ft.ClientPrefix,
			&ft.CreatedAt, &ft.LastModified, &ft.LastModifiedBy,
		); err != nil {
			return nil, fmt.Errorf("fromto.ListByCollection: scan: %w", err)
		}
		result = append(result, ft)
	}
	return result, rows.Err()
}

// Update replaces the `to` value of a fromto mapping.
func (r *FromToRepo) Update(ctx context.Context, schema string, ft *domain.FromTo) error {
	ft.LastModified = time.Now().UTC()
	ft.Collection = strings.ToUpper(ft.Collection)

	q := fmt.Sprintf(`
		UPDATE %s.fromto
		SET to_value=$1, last_modified=$2, last_modified_by=$3
		WHERE client_prefix=$4 AND collection=$5 AND from_value=$6
	`, schema)
	ct, err := r.pool.Exec(ctx, q,
		ft.To, ft.LastModified, ft.LastModifiedBy,
		ft.ClientPrefix, ft.Collection, ft.From,
	)
	if err != nil {
		return fmt.Errorf("fromto.Update: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a fromto entry.
func (r *FromToRepo) Delete(ctx context.Context, schema, clientPrefix, collection, from string) error {
	q := fmt.Sprintf(`DELETE FROM %s.fromto WHERE client_prefix=$1 AND collection=$2 AND from_value=$3`, schema)
	ct, err := r.pool.Exec(ctx, q, clientPrefix, strings.ToUpper(collection), from)
	if err != nil {
		return fmt.Errorf("fromto.Delete: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetByToAndCollection performs a reverse lookup: given a collection and a to_value,
// returns the first matching fromto entry. Used by FromToByValueAction.
func (r *FromToRepo) GetByToAndCollection(ctx context.Context, schema, clientPrefix, collection, toValue string) (*domain.FromTo, error) {
	q := fmt.Sprintf(`
		SELECT collection, from_value, to_value, client_prefix, created_at, last_modified, last_modified_by
		FROM %s.fromto
		WHERE client_prefix = $1 AND collection = $2 AND to_value = $3
		LIMIT 1
	`, schema)

	ft := &domain.FromTo{}
	err := r.pool.QueryRow(ctx, q, clientPrefix, strings.ToUpper(collection), toValue).Scan(
		&ft.Collection, &ft.From, &ft.To, &ft.ClientPrefix,
		&ft.CreatedAt, &ft.LastModified, &ft.LastModifiedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("fromto.GetByToAndCollection: %w", err)
	}
	return ft, nil
}

// ListFromByToAndCollection returns all from_value entries that map to the given
// to_value within a collection. Used by ListFromToByValueAction.
func (r *FromToRepo) ListFromByToAndCollection(ctx context.Context, schema, clientPrefix, collection, toValue string) ([]string, error) {
	q := fmt.Sprintf(`
		SELECT from_value
		FROM %s.fromto
		WHERE client_prefix = $1 AND collection = $2 AND to_value = $3
		ORDER BY from_value
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix, strings.ToUpper(collection), toValue)
	if err != nil {
		return nil, fmt.Errorf("fromto.ListFromByToAndCollection: %w", err)
	}
	defer rows.Close()

	var result []string
	for rows.Next() {
		var from string
		if err := rows.Scan(&from); err != nil {
			return nil, fmt.Errorf("fromto.ListFromByToAndCollection: scan: %w", err)
		}
		result = append(result, from)
	}
	return result, rows.Err()
}
