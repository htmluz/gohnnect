// Package dashboard provides the Dashboard interface and in-process implementation
// that tracks per-workflow execution counters in PostgreSQL.
package dashboard

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// Dashboard is the interface for tracking execution start/end per workflow.
type Dashboard interface {
	RecordStart(ctx context.Context, clientPrefix, workflowName, processType string, t time.Time) error
	RecordEnd(ctx context.Context, clientPrefix, workflowName, processType string, status domain.MonitoringStatus, t time.Time) error
}

// DBDashboard implements Dashboard using PostgreSQL.
type DBDashboard struct {
	pool   *pgxpool.Pool
	schema string
}

// New creates a new DBDashboard.
// schema is the per-tenant PostgreSQL schema (e.g. "tenant_acme").
func New(pool *pgxpool.Pool, schema string) *DBDashboard {
	return &DBDashboard{pool: pool, schema: schema}
}

// Factory creates DBDashboard instances bound to a specific schema.
type Factory struct {
	pool *pgxpool.Pool
}

// NewFactory creates a Factory.
func NewFactory(pool *pgxpool.Pool) *Factory {
	return &Factory{pool: pool}
}

// ForSchema returns a DBDashboard scoped to the given schema.
func (f *Factory) ForSchema(schema string) *DBDashboard {
	return New(f.pool, schema)
}

// RecordStart increments the running_count and sets last_execution_start.
func (d *DBDashboard) RecordStart(ctx context.Context, clientPrefix, workflowName, processType string, t time.Time) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.dashboard_execution
			(client_prefix, workflow_name, process_type, last_execution_start, running_count)
		VALUES ($1, $2, $3, $4, 1)
		ON CONFLICT (client_prefix, workflow_name, process_type) DO UPDATE
		SET last_execution_start = EXCLUDED.last_execution_start,
		    running_count = dashboard_execution.running_count + 1
	`, d.schema)
	_, err := d.pool.Exec(ctx, q, clientPrefix, workflowName, processType, t)
	if err != nil {
		return fmt.Errorf("dashboard: record start: %w", err)
	}
	return nil
}

// RecordEnd decrements the running_count and sets last_execution_end and status.
func (d *DBDashboard) RecordEnd(ctx context.Context, clientPrefix, workflowName, processType string, status domain.MonitoringStatus, t time.Time) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.dashboard_execution
			(client_prefix, workflow_name, process_type, last_execution_end, last_execution_status, running_count)
		VALUES ($1, $2, $3, $4, $5, 0)
		ON CONFLICT (client_prefix, workflow_name, process_type) DO UPDATE
		SET last_execution_end    = EXCLUDED.last_execution_end,
		    last_execution_status = EXCLUDED.last_execution_status,
		    running_count = GREATEST(0, dashboard_execution.running_count - 1)
	`, d.schema)
	_, err := d.pool.Exec(ctx, q, clientPrefix, workflowName, processType, t, status)
	if err != nil {
		return fmt.Errorf("dashboard: record end: %w", err)
	}
	return nil
}
