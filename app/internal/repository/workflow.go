// Package repository provides all SQL-backed data access functions.
package repository

import (
	"context"
	"crypto/md5" //nolint:gosec // used for structural diff, not security
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// WorkflowRepo handles CRUD operations for workflow tables.
type WorkflowRepo struct {
	pool         *pgxpool.Pool
	versionStore domain.VersionStore
}

// NewWorkflowRepo creates a WorkflowRepo.
func NewWorkflowRepo(pool *pgxpool.Pool, vs domain.VersionStore) *WorkflowRepo {
	return &WorkflowRepo{pool: pool, versionStore: vs}
}

// Create writes a new workflow to both workflow_staging and workflow simultaneously.
func (r *WorkflowRepo) Create(ctx context.Context, schema string, w *domain.WorkflowStaging) error {
	now := time.Now().UTC()
	w.CreatedAt = now
	w.LastModified = now
	domain.ApplyStagingDefaults(w)

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("workflow.Create: begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	stagingSQL := fmt.Sprintf(`
		INSERT INTO %s.workflow_staging
			(workflow_name, client_prefix, integration_type, starter_action,
			 url_reintegrate, active, workflow_description, routing_key,
			 timeout, multithread, log_level, last_modified_by, created_at, last_modified)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
	`, schema)

	_, err = tx.Exec(ctx, stagingSQL,
		w.WorkflowName, w.ClientPrefix, w.IntegrationType, w.StarterAction,
		w.URLReintegrate, w.Active, w.WorkflowDescription, w.RoutingKey,
		w.Timeout, w.Multithread, w.LogLevel, w.LastModifiedBy, w.CreatedAt, w.LastModified,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
			return ErrConflict
		}
		return fmt.Errorf("workflow.Create: insert staging: %w", err)
	}

	mainSQL := fmt.Sprintf(`
		INSERT INTO %s.workflow
			(workflow_name, client_prefix, integration_type, starter_action,
			 url_reintegrate, active, workflow_description, routing_key,
			 timeout, multithread, log_level, last_modified_by, created_at, last_modified,
			 max_failures_before_deactivation, emails_to_notify_after_failure,
			 pending_notification_about_deactivation, pending_job_scheduling_removal, consecutive_failure_count)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,0,'',false,false,0)
	`, schema)

	_, err = tx.Exec(ctx, mainSQL,
		w.WorkflowName, w.ClientPrefix, w.IntegrationType, w.StarterAction,
		w.URLReintegrate, w.Active, w.WorkflowDescription, w.RoutingKey,
		w.Timeout, w.Multithread, w.LogLevel, w.LastModifiedBy, w.CreatedAt, w.LastModified,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
			return ErrConflict
		}
		return fmt.Errorf("workflow.Create: insert main: %w", err)
	}

	return tx.Commit(ctx)
}

// SaveStaging writes only to workflow_staging (does not touch the main table).
func (r *WorkflowRepo) SaveStaging(ctx context.Context, schema string, w *domain.WorkflowStaging) error {
	w.LastModified = time.Now().UTC()
	domain.ApplyStagingDefaults(w)

	q := fmt.Sprintf(`
		UPDATE %s.workflow_staging
		SET integration_type = $1, starter_action = $2, url_reintegrate = $3,
		    active = $4, workflow_description = $5, routing_key = $6,
		    timeout = $7, multithread = $8, log_level = $9, last_modified_by = $10, last_modified = $11
		WHERE workflow_name = $12 AND client_prefix = $13
	`, schema)

	ct, err := r.pool.Exec(ctx, q,
		w.IntegrationType, w.StarterAction, w.URLReintegrate,
		w.Active, w.WorkflowDescription, w.RoutingKey,
		w.Timeout, w.Multithread, w.LogLevel, w.LastModifiedBy, w.LastModified,
		w.WorkflowName, w.ClientPrefix,
	)
	if err != nil {
		return fmt.Errorf("workflow.SaveStaging: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("workflow.SaveStaging: workflow not found: %s/%s", w.ClientPrefix, w.WorkflowName)
	}
	return nil
}

// GetStaging retrieves the staging version of a workflow.
func (r *WorkflowRepo) GetStaging(ctx context.Context, schema, clientPrefix, workflowName string) (*domain.WorkflowStaging, error) {
	q := fmt.Sprintf(`
		SELECT workflow_name, client_prefix, integration_type, starter_action,
		       url_reintegrate, active, workflow_description, routing_key,
		       timeout, multithread, log_level, last_modified_by, created_at, last_modified
		FROM %s.workflow_staging
		WHERE workflow_name = $1 AND client_prefix = $2
	`, schema)

	w := &domain.WorkflowStaging{}
	err := r.pool.QueryRow(ctx, q, workflowName, clientPrefix).Scan(
		&w.WorkflowName, &w.ClientPrefix, &w.IntegrationType, &w.StarterAction,
		&w.URLReintegrate, &w.Active, &w.WorkflowDescription, &w.RoutingKey,
		&w.Timeout, &w.Multithread, &w.LogLevel, &w.LastModifiedBy, &w.CreatedAt, &w.LastModified,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("workflow.GetStaging: %w", err)
	}
	return w, nil
}

// GetByName retrieves the live/main version of a workflow.
func (r *WorkflowRepo) GetByName(ctx context.Context, schema, clientPrefix, workflowName string) (*domain.Workflow, error) {
	q := fmt.Sprintf(`
		SELECT workflow_name, client_prefix, integration_type, starter_action,
		       url_reintegrate, active, workflow_description, routing_key,
		       timeout, multithread, log_level, last_modified_by, created_at, last_modified,
		       max_failures_before_deactivation, emails_to_notify_after_failure,
		       pending_notification_about_deactivation, pending_job_scheduling_removal,
		       consecutive_failure_count
		FROM %s.workflow
		WHERE workflow_name = $1 AND client_prefix = $2
	`, schema)

	w := &domain.Workflow{}
	err := r.pool.QueryRow(ctx, q, workflowName, clientPrefix).Scan(
		&w.WorkflowName, &w.ClientPrefix, &w.IntegrationType, &w.StarterAction,
		&w.URLReintegrate, &w.Active, &w.WorkflowDescription, &w.RoutingKey,
		&w.Timeout, &w.Multithread, &w.LogLevel, &w.LastModifiedBy, &w.CreatedAt, &w.LastModified,
		&w.MaxFailuresBeforeDeactivation, &w.EmailsToNotifyAfterFailure,
		&w.PendingNotificationAboutDeactivation, &w.PendingJobSchedulingRemoval,
		&w.ConsecutiveFailureCount,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("workflow.GetByName: %w", err)
	}
	return w, nil
}

// ListByClient lists all live workflows for a client.
func (r *WorkflowRepo) ListByClient(ctx context.Context, schema, clientPrefix string) ([]domain.Workflow, error) {
	q := fmt.Sprintf(`
		SELECT workflow_name, client_prefix, integration_type, starter_action,
		       url_reintegrate, active, workflow_description, routing_key,
		       timeout, multithread, log_level, last_modified_by, created_at, last_modified,
		       max_failures_before_deactivation, emails_to_notify_after_failure,
		       pending_notification_about_deactivation, pending_job_scheduling_removal,
		       consecutive_failure_count
		FROM %s.workflow
		WHERE client_prefix = $1
		ORDER BY workflow_name
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix)
	if err != nil {
		return nil, fmt.Errorf("workflow.ListByClient: %w", err)
	}
	defer rows.Close()

	var result []domain.Workflow
	for rows.Next() {
		var w domain.Workflow
		if err := rows.Scan(
			&w.WorkflowName, &w.ClientPrefix, &w.IntegrationType, &w.StarterAction,
			&w.URLReintegrate, &w.Active, &w.WorkflowDescription, &w.RoutingKey,
			&w.Timeout, &w.Multithread, &w.LogLevel, &w.LastModifiedBy, &w.CreatedAt, &w.LastModified,
			&w.MaxFailuresBeforeDeactivation, &w.EmailsToNotifyAfterFailure,
			&w.PendingNotificationAboutDeactivation, &w.PendingJobSchedulingRemoval,
			&w.ConsecutiveFailureCount,
		); err != nil {
			return nil, fmt.Errorf("workflow.ListByClient: scan: %w", err)
		}
		result = append(result, w)
	}
	return result, rows.Err()
}

// ListStagingByClient lists all staging workflows for a client.
func (r *WorkflowRepo) ListStagingByClient(ctx context.Context, schema, clientPrefix string) ([]domain.WorkflowStaging, error) {
	q := fmt.Sprintf(`
		SELECT workflow_name, client_prefix, integration_type, starter_action,
		       url_reintegrate, active, workflow_description, routing_key,
		       timeout, multithread, log_level, last_modified_by, created_at, last_modified
		FROM %s.workflow_staging
		WHERE client_prefix = $1
		ORDER BY workflow_name
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix)
	if err != nil {
		return nil, fmt.Errorf("workflow.ListStagingByClient: %w", err)
	}
	defer rows.Close()

	var result []domain.WorkflowStaging
	for rows.Next() {
		var w domain.WorkflowStaging
		if err := rows.Scan(
			&w.WorkflowName, &w.ClientPrefix, &w.IntegrationType, &w.StarterAction,
			&w.URLReintegrate, &w.Active, &w.WorkflowDescription, &w.RoutingKey,
			&w.Timeout, &w.Multithread, &w.LogLevel, &w.LastModifiedBy, &w.CreatedAt, &w.LastModified,
		); err != nil {
			return nil, fmt.Errorf("workflow.ListStagingByClient: scan: %w", err)
		}
		result = append(result, w)
	}
	return result, rows.Err()
}

// ApplyToMain promotes staging to the main table and archives the previous main to historic.
// If staging and main have the same definition hash, this is a no-op.
func (r *WorkflowRepo) ApplyToMain(ctx context.Context, schema, clientPrefix, workflowName string) error {
	staging, err := r.GetStaging(ctx, schema, clientPrefix, workflowName)
	if err != nil {
		return fmt.Errorf("workflow.ApplyToMain: get staging: %w", err)
	}

	main, err := r.GetByName(ctx, schema, clientPrefix, workflowName)
	if err != nil && err != ErrNotFound {
		return fmt.Errorf("workflow.ApplyToMain: get main: %w", err)
	}

	// Compute hashes to detect no-op.
	stagingHash := definitionHash(staging)
	if main != nil {
		mainDef := workflowToDefinition(main)
		if stagingHash == definitionHash(mainDef) {
			return nil // identical — no-op
		}
		// Archive current main to historic via VersionStore.
		def := workflowToDefinition(main)
		meta := domain.VersionMeta{
			ModifiedBy: main.LastModifiedBy,
			ModifiedAt: main.LastModified,
		}
		if _, err := r.versionStore.SaveVersion(ctx, schema, clientPrefix, workflowName, *def, meta); err != nil {
			return fmt.Errorf("workflow.ApplyToMain: save version: %w", err)
		}
	}

	// Promote staging to main.
	now := time.Now().UTC()
	q := fmt.Sprintf(`
		UPDATE %s.workflow
		SET integration_type = $1, starter_action = $2, url_reintegrate = $3,
		    active = $4, workflow_description = $5, routing_key = $6,
		    timeout = $7, multithread = $8, log_level = $9, last_modified_by = $10, last_modified = $11
		WHERE workflow_name = $12 AND client_prefix = $13
	`, schema)

	_, err = r.pool.Exec(ctx, q,
		staging.IntegrationType, staging.StarterAction, staging.URLReintegrate,
		staging.Active, staging.WorkflowDescription, staging.RoutingKey,
		staging.Timeout, staging.Multithread, staging.LogLevel, staging.LastModifiedBy, now,
		workflowName, clientPrefix,
	)
	if err != nil {
		return fmt.Errorf("workflow.ApplyToMain: update main: %w", err)
	}
	return nil
}

// RollbackStaging loads a historic version and writes it back to staging.
func (r *WorkflowRepo) RollbackStaging(ctx context.Context, schema, clientPrefix, workflowName, versionID string) error {
	def, err := r.versionStore.GetVersion(ctx, schema, clientPrefix, workflowName, versionID)
	if err != nil {
		return fmt.Errorf("workflow.RollbackStaging: get version: %w", err)
	}

	now := time.Now().UTC()
	q := fmt.Sprintf(`
		UPDATE %s.workflow_staging
		SET integration_type = $1, starter_action = $2, url_reintegrate = $3,
		    active = $4, workflow_description = $5, routing_key = $6,
		    timeout = $7, multithread = $8, log_level = $9, last_modified = $10
		WHERE workflow_name = $11 AND client_prefix = $12
	`, schema)

	_, err = r.pool.Exec(ctx, q,
		def.IntegrationType, def.StarterAction, def.URLReintegrate,
		def.Active, def.WorkflowDescription, def.RoutingKey,
		def.Timeout, def.Multithread, def.LogLevel, now,
		def.WorkflowName, clientPrefix,
	)
	if err != nil {
		return fmt.Errorf("workflow.RollbackStaging: update staging: %w", err)
	}
	return nil
}

// Delete removes the workflow from both staging and main tables.
func (r *WorkflowRepo) Delete(ctx context.Context, schema, clientPrefix, workflowName string) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("workflow.Delete: begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	for _, table := range []string{"workflow_staging", "workflow"} {
		q := fmt.Sprintf(`DELETE FROM %s.%s WHERE workflow_name = $1 AND client_prefix = $2`, schema, table)
		if _, err := tx.Exec(ctx, q, workflowName, clientPrefix); err != nil {
			return fmt.Errorf("workflow.Delete: %s: %w", table, err)
		}
	}

	return tx.Commit(ctx)
}

// UpdateFailureCount updates consecutive_failure_count and optionally deactivates the workflow.
func (r *WorkflowRepo) UpdateFailureCount(ctx context.Context, schema, clientPrefix, workflowName string, count int, deactivate bool) error {
	var q string
	if deactivate {
		q = fmt.Sprintf(`
			UPDATE %s.workflow
			SET consecutive_failure_count = $1,
			    active = 'N',
			    pending_notification_about_deactivation = true,
			    pending_job_scheduling_removal = true
			WHERE workflow_name = $2 AND client_prefix = $3
		`, schema)
	} else {
		q = fmt.Sprintf(`
			UPDATE %s.workflow
			SET consecutive_failure_count = $1
			WHERE workflow_name = $2 AND client_prefix = $3
		`, schema)
	}
	_, err := r.pool.Exec(ctx, q, count, workflowName, clientPrefix)
	return err
}

// ResetFailureCount resets consecutive_failure_count to 0 on success.
func (r *WorkflowRepo) ResetFailureCount(ctx context.Context, schema, clientPrefix, workflowName string) error {
	q := fmt.Sprintf(`
		UPDATE %s.workflow SET consecutive_failure_count = 0
		WHERE workflow_name = $1 AND client_prefix = $2
	`, schema)
	_, err := r.pool.Exec(ctx, q, workflowName, clientPrefix)
	return err
}

// ---- KeyValue ---------------------------------------------------------------

// UpsertKeyValue upserts a key-value pair.
func (r *WorkflowRepo) UpsertKeyValue(ctx context.Context, schema string, kv *domain.KeyValue) error {
	now := time.Now().UTC()
	q := fmt.Sprintf(`
		INSERT INTO %s.keyvalue (client_prefix, key, value, created_at, last_modified, last_modified_by)
		VALUES ($1,$2,$3,$4,$4,$5)
		ON CONFLICT (client_prefix, key) DO UPDATE
		SET value = EXCLUDED.value, last_modified = EXCLUDED.last_modified, last_modified_by = EXCLUDED.last_modified_by
	`, schema)
	_, err := r.pool.Exec(ctx, q, kv.ClientPrefix, kv.Key, kv.Value, now, kv.LastModifiedBy)
	return err
}

// GetKeyValue retrieves a single key-value.
func (r *WorkflowRepo) GetKeyValue(ctx context.Context, schema, clientPrefix, key string) (*domain.KeyValue, error) {
	q := fmt.Sprintf(`
		SELECT client_prefix, key, value, created_at, last_modified, last_modified_by
		FROM %s.keyvalue WHERE client_prefix = $1 AND key = $2
	`, schema)
	kv := &domain.KeyValue{}
	err := r.pool.QueryRow(ctx, q, clientPrefix, key).Scan(
		&kv.ClientPrefix, &kv.Key, &kv.Value, &kv.CreatedAt, &kv.LastModified, &kv.LastModifiedBy,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return kv, nil
}

// ListKeyValues returns all key-value entries for a client.
func (r *WorkflowRepo) ListKeyValues(ctx context.Context, schema, clientPrefix string) ([]domain.KeyValue, error) {
	q := fmt.Sprintf(`
		SELECT client_prefix, key, value, created_at, last_modified, last_modified_by
		FROM %s.keyvalue WHERE client_prefix = $1 ORDER BY key
	`, schema)
	rows, err := r.pool.Query(ctx, q, clientPrefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []domain.KeyValue
	for rows.Next() {
		var kv domain.KeyValue
		if err := rows.Scan(&kv.ClientPrefix, &kv.Key, &kv.Value, &kv.CreatedAt, &kv.LastModified, &kv.LastModifiedBy); err != nil {
			return nil, err
		}
		result = append(result, kv)
	}
	return result, rows.Err()
}

// DeleteKeyValue removes a key-value entry.
func (r *WorkflowRepo) DeleteKeyValue(ctx context.Context, schema, clientPrefix, key string) error {
	q := fmt.Sprintf(`DELETE FROM %s.keyvalue WHERE client_prefix = $1 AND key = $2`, schema)
	_, err := r.pool.Exec(ctx, q, clientPrefix, key)
	return err
}

// ---- hash helpers -----------------------------------------------------------

// definitionHash computes an MD5 of the definition columns, excluding
// lastModified, createdAt, lastModifiedBy, and deploy_description.
func definitionHash(def any) [16]byte {
	b, _ := json.Marshal(def)
	return md5.Sum(b) //nolint:gosec
}

func workflowToDefinition(w *domain.Workflow) *domain.WorkflowDefinition {
	return &domain.WorkflowDefinition{
		WorkflowName:        w.WorkflowName,
		ClientPrefix:        w.ClientPrefix,
		IntegrationType:     w.IntegrationType,
		StarterAction:       w.StarterAction,
		URLReintegrate:      w.URLReintegrate,
		Active:              w.Active,
		WorkflowDescription: w.WorkflowDescription,
		RoutingKey:          w.RoutingKey,
		Timeout:             w.Timeout,
		Multithread:         w.Multithread,
		LogLevel:            w.LogLevel,
	}
}
