package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// CredentialRepo handles CRUD for the credential table.
type CredentialRepo struct {
	pool *pgxpool.Pool
}

// NewCredentialRepo creates a CredentialRepo.
func NewCredentialRepo(pool *pgxpool.Pool) *CredentialRepo {
	return &CredentialRepo{pool: pool}
}

// Create inserts a new credential (password must already be encrypted by the caller).
func (r *CredentialRepo) Create(ctx context.Context, schema string, c *domain.Credential) error {
	now := time.Now().UTC()
	c.CreatedAt = now
	c.LastModified = now

	q := fmt.Sprintf(`
		INSERT INTO %s.credential
			(name, username, password, type, client_prefix, created_at, last_modified, last_modified_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, schema)

	_, err := r.pool.Exec(ctx, q,
		c.Name, c.Username, c.Password, c.Type, c.ClientPrefix,
		c.CreatedAt, c.LastModified, c.LastModifiedBy,
	)
	if err != nil {
		return fmt.Errorf("credential.Create: %w", err)
	}
	return nil
}

// GetByName retrieves a credential by name (includes encrypted password).
func (r *CredentialRepo) GetByName(ctx context.Context, schema, clientPrefix, name string) (*domain.Credential, error) {
	q := fmt.Sprintf(`
		SELECT name, username, password, type, client_prefix, created_at, last_modified, last_modified_by
		FROM %s.credential
		WHERE name = $1 AND client_prefix = $2
	`, schema)

	c := &domain.Credential{}
	err := r.pool.QueryRow(ctx, q, name, clientPrefix).Scan(
		&c.Name, &c.Username, &c.Password, &c.Type, &c.ClientPrefix,
		&c.CreatedAt, &c.LastModified, &c.LastModifiedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("credential.GetByName: %w", err)
	}
	return c, nil
}

// List returns all credentials for a client (passwords included — blank them in the handler).
func (r *CredentialRepo) List(ctx context.Context, schema, clientPrefix string) ([]domain.Credential, error) {
	q := fmt.Sprintf(`
		SELECT name, username, password, type, client_prefix, created_at, last_modified, last_modified_by
		FROM %s.credential
		WHERE client_prefix = $1
		ORDER BY name
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix)
	if err != nil {
		return nil, fmt.Errorf("credential.List: %w", err)
	}
	defer rows.Close()

	var result []domain.Credential
	for rows.Next() {
		var c domain.Credential
		if err := rows.Scan(
			&c.Name, &c.Username, &c.Password, &c.Type, &c.ClientPrefix,
			&c.CreatedAt, &c.LastModified, &c.LastModifiedBy,
		); err != nil {
			return nil, fmt.Errorf("credential.List: scan: %w", err)
		}
		result = append(result, c)
	}
	return result, rows.Err()
}

// Update replaces all mutable fields on a credential.
func (r *CredentialRepo) Update(ctx context.Context, schema string, c *domain.Credential) error {
	c.LastModified = time.Now().UTC()
	q := fmt.Sprintf(`
		UPDATE %s.credential
		SET username=$1, password=$2, type=$3, last_modified=$4, last_modified_by=$5
		WHERE name=$6 AND client_prefix=$7
	`, schema)
	ct, err := r.pool.Exec(ctx, q,
		c.Username, c.Password, c.Type, c.LastModified, c.LastModifiedBy,
		c.Name, c.ClientPrefix,
	)
	if err != nil {
		return fmt.Errorf("credential.Update: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a credential.
func (r *CredentialRepo) Delete(ctx context.Context, schema, clientPrefix, name string) error {
	q := fmt.Sprintf(`DELETE FROM %s.credential WHERE name=$1 AND client_prefix=$2`, schema)
	ct, err := r.pool.Exec(ctx, q, name, clientPrefix)
	if err != nil {
		return fmt.Errorf("credential.Delete: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
