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

// ParameterRepo handles CRUD for the parameters table.
type ParameterRepo struct {
	pool *pgxpool.Pool
}

// NewParameterRepo creates a ParameterRepo.
func NewParameterRepo(pool *pgxpool.Pool) *ParameterRepo {
	return &ParameterRepo{pool: pool}
}

// Create inserts a new parameter (value must already be encrypted by the caller).
func (r *ParameterRepo) Create(ctx context.Context, schema string, p *domain.Parameter) error {
	now := time.Now().UTC()
	p.CreatedAt = now
	p.LastModified = now

	q := fmt.Sprintf(`
		INSERT INTO %s.parameters
			(name, value, description, client_prefix, created_at, last_modified, last_modified_by)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, schema)

	_, err := r.pool.Exec(ctx, q,
		p.Name, p.Value, p.Description, p.ClientPrefix,
		p.CreatedAt, p.LastModified, p.LastModifiedBy,
	)
	if err != nil {
		return fmt.Errorf("parameter.Create: %w", err)
	}
	return nil
}

// GetByName retrieves a parameter by name (value is encrypted — decrypt in service layer).
func (r *ParameterRepo) GetByName(ctx context.Context, schema, clientPrefix, name string) (*domain.Parameter, error) {
	q := fmt.Sprintf(`
		SELECT name, value, description, client_prefix, created_at, last_modified, last_modified_by
		FROM %s.parameters
		WHERE name = $1 AND client_prefix = $2
	`, schema)

	p := &domain.Parameter{}
	err := r.pool.QueryRow(ctx, q, name, clientPrefix).Scan(
		&p.Name, &p.Value, &p.Description, &p.ClientPrefix,
		&p.CreatedAt, &p.LastModified, &p.LastModifiedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("parameter.GetByName: %w", err)
	}
	return p, nil
}

// List returns all parameters for a client.
func (r *ParameterRepo) List(ctx context.Context, schema, clientPrefix string) ([]domain.Parameter, error) {
	q := fmt.Sprintf(`
		SELECT name, value, description, client_prefix, created_at, last_modified, last_modified_by
		FROM %s.parameters
		WHERE client_prefix = $1
		ORDER BY name
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix)
	if err != nil {
		return nil, fmt.Errorf("parameter.List: %w", err)
	}
	defer rows.Close()

	var result []domain.Parameter
	for rows.Next() {
		var p domain.Parameter
		if err := rows.Scan(
			&p.Name, &p.Value, &p.Description, &p.ClientPrefix,
			&p.CreatedAt, &p.LastModified, &p.LastModifiedBy,
		); err != nil {
			return nil, fmt.Errorf("parameter.List: scan: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// Update replaces mutable fields on a parameter.
func (r *ParameterRepo) Update(ctx context.Context, schema string, p *domain.Parameter) error {
	p.LastModified = time.Now().UTC()
	q := fmt.Sprintf(`
		UPDATE %s.parameters
		SET value=$1, description=$2, last_modified=$3, last_modified_by=$4
		WHERE name=$5 AND client_prefix=$6
	`, schema)
	ct, err := r.pool.Exec(ctx, q,
		p.Value, p.Description, p.LastModified, p.LastModifiedBy,
		p.Name, p.ClientPrefix,
	)
	if err != nil {
		return fmt.Errorf("parameter.Update: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a parameter.
func (r *ParameterRepo) Delete(ctx context.Context, schema, clientPrefix, name string) error {
	q := fmt.Sprintf(`DELETE FROM %s.parameters WHERE name=$1 AND client_prefix=$2`, schema)
	ct, err := r.pool.Exec(ctx, q, name, clientPrefix)
	if err != nil {
		return fmt.Errorf("parameter.Delete: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetLogFlags queries the parameters table for the three log-suppression flags:
//   - ignoreLog.{processType}.{integrationID}   → suppress all non-ERROR logs
//   - ignoreInfo.{processType}.{integrationID}  → suppress INFO (effective: WARN)
//   - ignoreDebug.{processType}.{integrationID} → suppress DEBUG (effective: INFO)
//
// Any flag whose value is the string "true" (case-insensitive) is considered set.
// Missing keys are silently treated as false.
func (r *ParameterRepo) GetLogFlags(ctx context.Context, schema, clientPrefix, processType, integrationID string) (ignoreLog, ignoreInfo, ignoreDebug bool, err error) {
	keys := []string{
		fmt.Sprintf("ignoreLog.%s.%s", processType, integrationID),
		fmt.Sprintf("ignoreInfo.%s.%s", processType, integrationID),
		fmt.Sprintf("ignoreDebug.%s.%s", processType, integrationID),
	}

	q := fmt.Sprintf(`
		SELECT name, value FROM %s.parameters
		WHERE client_prefix = $1 AND name = ANY($2)
	`, schema)

	rows, qErr := r.pool.Query(ctx, q, clientPrefix, keys)
	if qErr != nil {
		return false, false, false, fmt.Errorf("parameter.GetLogFlags: %w", qErr)
	}
	defer rows.Close()

	for rows.Next() {
		var name, value string
		if sErr := rows.Scan(&name, &value); sErr != nil {
			continue
		}
		isTrue := strings.EqualFold(value, "true")
		switch {
		case strings.HasPrefix(name, "ignoreLog."):
			ignoreLog = isTrue
		case strings.HasPrefix(name, "ignoreInfo."):
			ignoreInfo = isTrue
		case strings.HasPrefix(name, "ignoreDebug."):
			ignoreDebug = isTrue
		}
	}
	return ignoreLog, ignoreInfo, ignoreDebug, rows.Err()
}
