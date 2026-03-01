package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// ScheduleRepo handles CRUD for the job_schedule table.
type ScheduleRepo struct {
	pool *pgxpool.Pool
}

// NewScheduleRepo creates a ScheduleRepo.
func NewScheduleRepo(pool *pgxpool.Pool) *ScheduleRepo {
	return &ScheduleRepo{pool: pool}
}

// Upsert inserts or updates a job schedule.
func (r *ScheduleRepo) Upsert(ctx context.Context, schema string, s *domain.JobSchedule) error {
	now := time.Now().UTC()
	q := fmt.Sprintf(`
		INSERT INTO %s.job_schedule
			(client_prefix, workflow_name, cron_expression, pool_name, timeout, multithread,
			 active, next_run_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,now(),now())
		ON CONFLICT (client_prefix, workflow_name) DO UPDATE
		SET cron_expression = EXCLUDED.cron_expression,
		    pool_name       = EXCLUDED.pool_name,
		    timeout         = EXCLUDED.timeout,
		    multithread     = EXCLUDED.multithread,
		    active          = EXCLUDED.active,
		    next_run_at     = EXCLUDED.next_run_at,
		    updated_at      = $9
	`, schema)
	_, err := r.pool.Exec(ctx, q,
		s.ClientPrefix, s.WorkflowName, s.CronExpression, s.PoolName,
		s.Timeout, s.Multithread, s.Active, s.NextRunAt, now,
	)
	if err != nil {
		return fmt.Errorf("schedule.Upsert: %w", err)
	}
	return nil
}

// Deactivate sets active=false for a job schedule.
func (r *ScheduleRepo) Deactivate(ctx context.Context, schema, clientPrefix, workflowName string) error {
	q := fmt.Sprintf(`
		UPDATE %s.job_schedule SET active = false, updated_at = now()
		WHERE client_prefix = $1 AND workflow_name = $2
	`, schema)
	_, err := r.pool.Exec(ctx, q, clientPrefix, workflowName)
	if err != nil {
		return fmt.Errorf("schedule.Deactivate: %w", err)
	}
	return nil
}

// ClaimDue claims all due active schedules using SELECT FOR UPDATE SKIP LOCKED.
// Returns rows where active=true AND next_run_at <= now.
func (r *ScheduleRepo) ClaimDue(ctx context.Context, schema string) ([]domain.JobSchedule, error) {
	q := fmt.Sprintf(`
		SELECT id, client_prefix, workflow_name, cron_expression, pool_name, timeout, multithread,
		       active, next_run_at, last_run_at, created_at, updated_at
		FROM %s.job_schedule
		WHERE active = true AND next_run_at <= now()
		FOR UPDATE SKIP LOCKED
	`, schema)

	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("schedule.ClaimDue: %w", err)
	}
	defer rows.Close()

	var result []domain.JobSchedule
	for rows.Next() {
		var s domain.JobSchedule
		if err := rows.Scan(
			&s.ID, &s.ClientPrefix, &s.WorkflowName, &s.CronExpression, &s.PoolName,
			&s.Timeout, &s.Multithread, &s.Active, &s.NextRunAt, &s.LastRunAt,
			&s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("schedule.ClaimDue: scan: %w", err)
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

// UpdateNextRun sets next_run_at and last_run_at after a successful schedule tick.
func (r *ScheduleRepo) UpdateNextRun(ctx context.Context, schema, id string, nextRun, lastRun time.Time) error {
	q := fmt.Sprintf(`
		UPDATE %s.job_schedule
		SET next_run_at = $1, last_run_at = $2, updated_at = now()
		WHERE id = $3
	`, schema)
	_, err := r.pool.Exec(ctx, q, nextRun, lastRun, id)
	if err != nil {
		return fmt.Errorf("schedule.UpdateNextRun: %w", err)
	}
	return nil
}

// ClearPendingRemoval sets job_schedule.active=false and clears the flag on the workflow.
func (r *ScheduleRepo) ClearPendingRemoval(ctx context.Context, schema, clientPrefix, workflowName string) error {
	schedQ := fmt.Sprintf(`
		UPDATE %s.job_schedule SET active = false, updated_at = now()
		WHERE client_prefix = $1 AND workflow_name = $2
	`, schema)
	if _, err := r.pool.Exec(ctx, schedQ, clientPrefix, workflowName); err != nil {
		return fmt.Errorf("schedule.ClearPendingRemoval: deactivate schedule: %w", err)
	}

	wfQ := fmt.Sprintf(`
		UPDATE %s.workflow SET pending_job_scheduling_removal = false
		WHERE client_prefix = $1 AND workflow_name = $2
	`, schema)
	if _, err := r.pool.Exec(ctx, wfQ, clientPrefix, workflowName); err != nil {
		return fmt.Errorf("schedule.ClearPendingRemoval: clear workflow flag: %w", err)
	}
	return nil
}

// GetByWorkflow retrieves a job schedule by workflow identity.
func (r *ScheduleRepo) GetByWorkflow(ctx context.Context, schema, clientPrefix, workflowName string) (*domain.JobSchedule, error) {
	q := fmt.Sprintf(`
		SELECT id, client_prefix, workflow_name, cron_expression, pool_name, timeout, multithread,
		       active, next_run_at, last_run_at, created_at, updated_at
		FROM %s.job_schedule
		WHERE client_prefix = $1 AND workflow_name = $2
	`, schema)

	s := &domain.JobSchedule{}
	err := r.pool.QueryRow(ctx, q, clientPrefix, workflowName).Scan(
		&s.ID, &s.ClientPrefix, &s.WorkflowName, &s.CronExpression, &s.PoolName,
		&s.Timeout, &s.Multithread, &s.Active, &s.NextRunAt, &s.LastRunAt,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("schedule.GetByWorkflow: %w", err)
	}
	return s, nil
}
