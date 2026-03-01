package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// AICatalogRepo handles CRUD for the ai_catalog table.
type AICatalogRepo struct {
	pool *pgxpool.Pool
}

// NewAICatalogRepo creates an AICatalogRepo.
func NewAICatalogRepo(pool *pgxpool.Pool) *AICatalogRepo {
	return &AICatalogRepo{pool: pool}
}

// Create inserts a new AI catalog entry.
func (r *AICatalogRepo) Create(ctx context.Context, schema string, a *domain.AIConfig) error {
	now := time.Now().UTC()
	a.CreatedAt = now
	a.LastModified = now

	q := fmt.Sprintf(`
		INSERT INTO %s.ai_catalog
			(client_prefix, provider, name, hash_key, active, json_config, created_at, last_modified, last_modified_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id
	`, schema)

	err := r.pool.QueryRow(ctx, q,
		a.ClientPrefix, a.Provider, a.Name, a.HashKey, a.Active, a.JSON,
		a.CreatedAt, a.LastModified, a.LastModifiedBy,
	).Scan(&a.ID)
	if err != nil {
		return fmt.Errorf("ai_catalog.Create: %w", err)
	}
	return nil
}

// GetByHashKey retrieves an AI config by hash_key.
func (r *AICatalogRepo) GetByHashKey(ctx context.Context, schema, clientPrefix, hashKey string) (*domain.AIConfig, error) {
	q := fmt.Sprintf(`
		SELECT id, client_prefix, provider, name, hash_key, active, json_config, created_at, last_modified, last_modified_by
		FROM %s.ai_catalog
		WHERE client_prefix = $1 AND hash_key = $2
	`, schema)

	a := &domain.AIConfig{}
	err := r.pool.QueryRow(ctx, q, clientPrefix, hashKey).Scan(
		&a.ID, &a.ClientPrefix, &a.Provider, &a.Name, &a.HashKey, &a.Active, &a.JSON,
		&a.CreatedAt, &a.LastModified, &a.LastModifiedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("ai_catalog.GetByHashKey: %w", err)
	}
	return a, nil
}

// GetByID retrieves an AI config by its numeric ID.
func (r *AICatalogRepo) GetByID(ctx context.Context, schema string, id int64) (*domain.AIConfig, error) {
	q := fmt.Sprintf(`
		SELECT id, client_prefix, provider, name, hash_key, active, json_config, created_at, last_modified, last_modified_by
		FROM %s.ai_catalog
		WHERE id = $1
	`, schema)

	a := &domain.AIConfig{}
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&a.ID, &a.ClientPrefix, &a.Provider, &a.Name, &a.HashKey, &a.Active, &a.JSON,
		&a.CreatedAt, &a.LastModified, &a.LastModifiedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("ai_catalog.GetByID: %w", err)
	}
	return a, nil
}

// List returns all AI catalog entries for a client.
func (r *AICatalogRepo) List(ctx context.Context, schema, clientPrefix string) ([]domain.AIConfig, error) {
	q := fmt.Sprintf(`
		SELECT id, client_prefix, provider, name, hash_key, active, json_config, created_at, last_modified, last_modified_by
		FROM %s.ai_catalog
		WHERE client_prefix = $1
		ORDER BY name
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix)
	if err != nil {
		return nil, fmt.Errorf("ai_catalog.List: %w", err)
	}
	defer rows.Close()

	var result []domain.AIConfig
	for rows.Next() {
		var a domain.AIConfig
		if err := rows.Scan(
			&a.ID, &a.ClientPrefix, &a.Provider, &a.Name, &a.HashKey, &a.Active, &a.JSON,
			&a.CreatedAt, &a.LastModified, &a.LastModifiedBy,
		); err != nil {
			return nil, fmt.Errorf("ai_catalog.List: scan: %w", err)
		}
		result = append(result, a)
	}
	return result, rows.Err()
}

// Update replaces mutable fields on an AI catalog entry.
func (r *AICatalogRepo) Update(ctx context.Context, schema string, a *domain.AIConfig) error {
	a.LastModified = time.Now().UTC()
	q := fmt.Sprintf(`
		UPDATE %s.ai_catalog
		SET provider=$1, name=$2, active=$3, json_config=$4, last_modified=$5, last_modified_by=$6
		WHERE id=$7 AND client_prefix=$8
	`, schema)
	ct, err := r.pool.Exec(ctx, q,
		a.Provider, a.Name, a.Active, a.JSON, a.LastModified, a.LastModifiedBy,
		a.ID, a.ClientPrefix,
	)
	if err != nil {
		return fmt.Errorf("ai_catalog.Update: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes an AI catalog entry.
func (r *AICatalogRepo) Delete(ctx context.Context, schema string, id int64, clientPrefix string) error {
	q := fmt.Sprintf(`DELETE FROM %s.ai_catalog WHERE id=$1 AND client_prefix=$2`, schema)
	ct, err := r.pool.Exec(ctx, q, id, clientPrefix)
	if err != nil {
		return fmt.Errorf("ai_catalog.Delete: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
