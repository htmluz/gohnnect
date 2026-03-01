package repository

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// DBVersionStore implements domain.VersionStore using workflow_historic.
type DBVersionStore struct {
	pool *pgxpool.Pool
}

// NewDBVersionStore creates a DBVersionStore.
func NewDBVersionStore(pool *pgxpool.Pool) *DBVersionStore {
	return &DBVersionStore{pool: pool}
}

// SaveVersion writes a definition snapshot to workflow_historic and returns
// the stringified bigint PK as the version ID.
func (s *DBVersionStore) SaveVersion(ctx context.Context, schema, clientPrefix, workflowName string, def domain.WorkflowDefinition, meta domain.VersionMeta) (string, error) {
	q := fmt.Sprintf(`
		INSERT INTO %s.workflow_historic
			(workflow_name, client_prefix, integration_type, starter_action,
			 url_reintegrate, active, workflow_description, routing_key,
			 timeout, multithread, log_level, last_modified_by, created_at, last_modified)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		RETURNING id
	`, schema)

	var id int64
	err := s.pool.QueryRow(ctx, q,
		def.WorkflowName, def.ClientPrefix, def.IntegrationType, def.StarterAction,
		def.URLReintegrate, def.Active, def.WorkflowDescription, def.RoutingKey,
		def.Timeout, def.Multithread, def.LogLevel, meta.ModifiedBy, def.CreatedAt, meta.ModifiedAt,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("version_store.SaveVersion: %w", err)
	}
	return strconv.FormatInt(id, 10), nil
}

// ListVersions returns version summaries for a workflow, newest first.
func (s *DBVersionStore) ListVersions(ctx context.Context, schema, clientPrefix, workflowName string) ([]domain.VersionSummary, error) {
	q := fmt.Sprintf(`
		SELECT id, last_modified_by, last_modified
		FROM %s.workflow_historic
		WHERE workflow_name = $1 AND client_prefix = $2
		ORDER BY id DESC
	`, schema)

	rows, err := s.pool.Query(ctx, q, workflowName, clientPrefix)
	if err != nil {
		return nil, fmt.Errorf("version_store.ListVersions: %w", err)
	}
	defer rows.Close()

	var result []domain.VersionSummary
	for rows.Next() {
		var id int64
		var vs domain.VersionSummary
		if err := rows.Scan(&id, &vs.ModifiedBy, &vs.ModifiedAt); err != nil {
			return nil, fmt.Errorf("version_store.ListVersions: scan: %w", err)
		}
		vs.ID = strconv.FormatInt(id, 10)
		result = append(result, vs)
	}
	return result, rows.Err()
}

// GetVersion returns a single historic version by its numeric ID.
// workflowName is ignored — the auto-increment PK uniquely identifies the record.
func (s *DBVersionStore) GetVersion(ctx context.Context, schema, clientPrefix, _ /*workflowName*/, versionID string) (*domain.WorkflowDefinition, error) {
	id, err := strconv.ParseInt(versionID, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("version_store.GetVersion: invalid id %q: %w", versionID, err)
	}

	q := fmt.Sprintf(`
		SELECT workflow_name, client_prefix, integration_type, starter_action,
		       url_reintegrate, active, workflow_description, routing_key,
		       timeout, multithread, log_level, last_modified_by, created_at, last_modified
		FROM %s.workflow_historic
		WHERE id = $1 AND client_prefix = $2
	`, schema)

	def := &domain.WorkflowDefinition{}
	err = s.pool.QueryRow(ctx, q, id, clientPrefix).Scan(
		&def.WorkflowName, &def.ClientPrefix, &def.IntegrationType, &def.StarterAction,
		&def.URLReintegrate, &def.Active, &def.WorkflowDescription, &def.RoutingKey,
		&def.Timeout, &def.Multithread, &def.LogLevel, &def.LastModifiedBy, &def.CreatedAt, &def.LastModified,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("version_store.GetVersion: %w", err)
	}
	return def, nil
}
