package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// CrudDatabaseRepo handles CRUD for the cruddatabase table.
type CrudDatabaseRepo struct {
	pool *pgxpool.Pool
}

// NewCrudDatabaseRepo creates a CrudDatabaseRepo.
func NewCrudDatabaseRepo(pool *pgxpool.Pool) *CrudDatabaseRepo {
	return &CrudDatabaseRepo{pool: pool}
}

// Create inserts a new database configuration (urlConnection must already be encrypted).
func (r *CrudDatabaseRepo) Create(ctx context.Context, schema string, d *domain.DatabaseConfig) error {
	now := time.Now().UTC()
	d.CreatedAt = now
	d.LastModified = now

	q := fmt.Sprintf(`
		INSERT INTO %s.cruddatabase
			(tenant, client_prefix, classname, url_connection, credential_name, active,
			 created_at, last_modified, last_modified_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, schema)

	_, err := r.pool.Exec(ctx, q,
		d.Tenant, d.ClientPrefix, d.Classname, d.URLConnection, d.CredentialName,
		d.Active, d.CreatedAt, d.LastModified, d.LastModifiedBy,
	)
	if err != nil {
		if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == pgerrcode.UniqueViolation {
			return ErrConflict
		}
		return fmt.Errorf("cruddatabase.Create: %w", err)
	}
	return nil
}

// GetByTenant retrieves a database configuration by tenant name.
func (r *CrudDatabaseRepo) GetByTenant(ctx context.Context, schema, clientPrefix, tenant string) (*domain.DatabaseConfig, error) {
	q := fmt.Sprintf(`
		SELECT tenant, client_prefix, classname, url_connection, credential_name, active,
		       created_at, last_modified, last_modified_by
		FROM %s.cruddatabase
		WHERE tenant = $1 AND client_prefix = $2
	`, schema)

	d := &domain.DatabaseConfig{}
	err := r.pool.QueryRow(ctx, q, tenant, clientPrefix).Scan(
		&d.Tenant, &d.ClientPrefix, &d.Classname, &d.URLConnection, &d.CredentialName,
		&d.Active, &d.CreatedAt, &d.LastModified, &d.LastModifiedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("cruddatabase.GetByTenant: %w", err)
	}
	return d, nil
}

// List returns all database configurations for a client.
func (r *CrudDatabaseRepo) List(ctx context.Context, schema, clientPrefix string) ([]domain.DatabaseConfig, error) {
	q := fmt.Sprintf(`
		SELECT tenant, client_prefix, classname, url_connection, credential_name, active,
		       created_at, last_modified, last_modified_by
		FROM %s.cruddatabase
		WHERE client_prefix = $1
		ORDER BY tenant
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix)
	if err != nil {
		return nil, fmt.Errorf("cruddatabase.List: %w", err)
	}
	defer rows.Close()

	var result []domain.DatabaseConfig
	for rows.Next() {
		var d domain.DatabaseConfig
		if err := rows.Scan(
			&d.Tenant, &d.ClientPrefix, &d.Classname, &d.URLConnection, &d.CredentialName,
			&d.Active, &d.CreatedAt, &d.LastModified, &d.LastModifiedBy,
		); err != nil {
			return nil, fmt.Errorf("cruddatabase.List: scan: %w", err)
		}
		result = append(result, d)
	}
	return result, rows.Err()
}

// Update replaces all mutable fields on a database configuration.
func (r *CrudDatabaseRepo) Update(ctx context.Context, schema string, d *domain.DatabaseConfig) error {
	d.LastModified = time.Now().UTC()
	q := fmt.Sprintf(`
		UPDATE %s.cruddatabase
		SET classname=$1, url_connection=$2, credential_name=$3, active=$4,
		    last_modified=$5, last_modified_by=$6
		WHERE tenant=$7 AND client_prefix=$8
	`, schema)
	ct, err := r.pool.Exec(ctx, q,
		d.Classname, d.URLConnection, d.CredentialName, d.Active,
		d.LastModified, d.LastModifiedBy,
		d.Tenant, d.ClientPrefix,
	)
	if err != nil {
		return fmt.Errorf("cruddatabase.Update: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a database configuration.
func (r *CrudDatabaseRepo) Delete(ctx context.Context, schema, clientPrefix, tenant string) error {
	q := fmt.Sprintf(`DELETE FROM %s.cruddatabase WHERE tenant=$1 AND client_prefix=$2`, schema)
	ct, err := r.pool.Exec(ctx, q, tenant, clientPrefix)
	if err != nil {
		return fmt.Errorf("cruddatabase.Delete: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
