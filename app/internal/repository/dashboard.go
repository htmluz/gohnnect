package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// DashboardRepo handles upserts for the dashboard_execution table.
type DashboardRepo struct {
	pool *pgxpool.Pool
}

// NewDashboardRepo creates a DashboardRepo.
func NewDashboardRepo(pool *pgxpool.Pool) *DashboardRepo {
	return &DashboardRepo{pool: pool}
}

// RecordStart increments the running_count and sets last_execution_start.
func (r *DashboardRepo) RecordStart(ctx context.Context, schema, clientPrefix, workflowName, processType string, t time.Time) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.dashboard_execution
			(client_prefix, workflow_name, process_type, last_execution_start, running_count)
		VALUES ($1,$2,$3,$4,1)
		ON CONFLICT (client_prefix, workflow_name, process_type) DO UPDATE
		SET last_execution_start = EXCLUDED.last_execution_start,
		    running_count = dashboard_execution.running_count + 1
	`, schema)
	_, err := r.pool.Exec(ctx, q, clientPrefix, workflowName, processType, t)
	if err != nil {
		return fmt.Errorf("dashboard.RecordStart: %w", err)
	}
	return nil
}

// RecordEnd decrements the running_count and sets last_execution_end and status.
func (r *DashboardRepo) RecordEnd(ctx context.Context, schema, clientPrefix, workflowName, processType string, status domain.MonitoringStatus, t time.Time) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.dashboard_execution
			(client_prefix, workflow_name, process_type, last_execution_end, last_execution_status, running_count)
		VALUES ($1,$2,$3,$4,$5,0)
		ON CONFLICT (client_prefix, workflow_name, process_type) DO UPDATE
		SET last_execution_end    = EXCLUDED.last_execution_end,
		    last_execution_status = EXCLUDED.last_execution_status,
		    running_count = GREATEST(0, dashboard_execution.running_count - 1)
	`, schema)
	_, err := r.pool.Exec(ctx, q, clientPrefix, workflowName, processType, t, status)
	if err != nil {
		return fmt.Errorf("dashboard.RecordEnd: %w", err)
	}
	return nil
}

// List returns all dashboard entries for a client.
func (r *DashboardRepo) List(ctx context.Context, schema, clientPrefix string) ([]domain.DashboardExecution, error) {
	q := fmt.Sprintf(`
		SELECT client_prefix, workflow_name, process_type,
		       last_execution_start, last_execution_end, last_execution_status, running_count
		FROM %s.dashboard_execution
		WHERE client_prefix = $1
		ORDER BY workflow_name, process_type
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix)
	if err != nil {
		return nil, fmt.Errorf("dashboard.List: %w", err)
	}
	defer rows.Close()

	var result []domain.DashboardExecution
	for rows.Next() {
		var d domain.DashboardExecution
		if err := rows.Scan(
			&d.ClientPrefix, &d.WorkflowName, &d.ProcessType,
			&d.LastExecutionStart, &d.LastExecutionEnd, &d.LastExecutionStatus, &d.RunningCount,
		); err != nil {
			return nil, fmt.Errorf("dashboard.List: scan: %w", err)
		}
		result = append(result, d)
	}
	return result, rows.Err()
}
