// Package monitoring provides the Monitor interface and in-process implementation
// that writes execution records directly to PostgreSQL. No HTTP round-trips.
package monitoring

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
)

// Monitor is the interface for recording workflow execution data.
type Monitor interface {
	CreateProcess(ctx context.Context, p *domain.MonitoringProcess) error
	FinishProcess(ctx context.Context, id string, status domain.MonitoringStatus, endTime time.Time) error
	AddLine(ctx context.Context, line *domain.MonitoringLine) (int64, error)
	AddDetails(ctx context.Context, lineID int64, details map[string]any) error
	GetProcess(ctx context.Context, clientPrefix, id string) (*domain.MonitoringProcess, error)
	UpdateTotalBytes(ctx context.Context, id string, additionalBytes int64) error
}

// DBMonitor implements Monitor using PostgreSQL.
type DBMonitor struct {
	pool   *pgxpool.Pool
	schema string
}

// New creates a new DBMonitor.
// schema is the per-tenant PostgreSQL schema (e.g. "tenant_acme").
func New(pool *pgxpool.Pool, schema string) *DBMonitor {
	return &DBMonitor{pool: pool, schema: schema}
}

// Factory creates DBMonitor instances bound to a specific schema.
// Use this when the schema is only known at request time.
type Factory struct {
	pool *pgxpool.Pool
}

// NewFactory creates a Factory.
func NewFactory(pool *pgxpool.Pool) *Factory {
	return &Factory{pool: pool}
}

// ForSchema returns a DBMonitor scoped to the given schema.
func (f *Factory) ForSchema(schema string) *DBMonitor {
	return New(f.pool, schema)
}

// ForClientPrefix returns a DBMonitor scoped to the schema derived from clientPrefix.
// Falls back to "public" if clientPrefix is empty.
func (f *Factory) ForClientPrefix(clientPrefix string) *DBMonitor {
	schema := db.SchemaFromClientPrefix(clientPrefix)
	if schema == "" {
		schema = "public"
	}
	return New(f.pool, schema)
}

// SchemaForClient derives the per-tenant schema name from a clientPrefix.
// Falls back to "public" if clientPrefix is empty.
func (f *Factory) SchemaForClient(clientPrefix string) string {
	if clientPrefix == "" {
		return "public"
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// CreateProcess inserts a new monitoring process record with RUNNING status.
func (m *DBMonitor) CreateProcess(ctx context.Context, p *domain.MonitoringProcess) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.monitoring_process
			(monitoring_process_id, process_type, integration_identifier, result_status,
			 start_date_time, end_date_time, is_job, client_prefix, total_bytes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, m.schema)
	_, err := m.pool.Exec(ctx, q,
		p.MonitoringProcessID,
		p.ProcessType,
		p.IntegrationIdentifier,
		p.ResultStatus,
		p.StartDateTime,
		p.EndDateTime,
		p.IsJob,
		p.ClientPrefix,
		p.TotalBytes,
	)
	if err != nil {
		return fmt.Errorf("monitoring: create process: %w", err)
	}
	return nil
}

// FinishProcess updates the status and end time of a monitoring process.
func (m *DBMonitor) FinishProcess(ctx context.Context, id string, status domain.MonitoringStatus, endTime time.Time) error {
	q := fmt.Sprintf(`
		UPDATE %s.monitoring_process
		SET result_status = $1, end_date_time = $2
		WHERE monitoring_process_id = $3
	`, m.schema)
	_, err := m.pool.Exec(ctx, q, status, endTime, id)
	if err != nil {
		return fmt.Errorf("monitoring: finish process: %w", err)
	}
	return nil
}

// AddLine inserts a log line and returns its generated ID.
func (m *DBMonitor) AddLine(ctx context.Context, line *domain.MonitoringLine) (int64, error) {
	msg := line.Message
	if len(msg) > domain.MaxMessageBytes {
		msg = msg[:domain.MaxMessageBytes-14] + "...[truncated]"
	}

	var id int64
	err := m.pool.QueryRow(ctx, fmt.Sprintf(`
		INSERT INTO %s.monitoring_line
			(monitoring_process_id, timestamp, level, message, has_details,
			 id_to_reintegrate, client_prefix, action_name, action_type)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id
	`, m.schema),
		line.MonitoringProcessID,
		line.Timestamp,
		line.Level,
		msg,
		line.HasDetails,
		line.IDToReintegrate,
		line.ClientPrefix,
		line.ActionName,
		line.ActionType,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("monitoring: add line: %w", err)
	}
	return id, nil
}

// AddDetails stores a large details blob for a monitoring line.
func (m *DBMonitor) AddDetails(ctx context.Context, lineID int64, details map[string]any) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.monitoring_line_details (line_id, details)
		VALUES ($1, $2)
		ON CONFLICT (line_id) DO UPDATE SET details = EXCLUDED.details
	`, m.schema)
	_, err := m.pool.Exec(ctx, q, lineID, details)
	if err != nil {
		return fmt.Errorf("monitoring: add details: %w", err)
	}
	return nil
}

// GetProcess retrieves a monitoring process and its lines.
func (m *DBMonitor) GetProcess(ctx context.Context, clientPrefix, id string) (*domain.MonitoringProcess, error) {
	p := &domain.MonitoringProcess{}
	err := m.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT monitoring_process_id, process_type, integration_identifier, result_status,
		       start_date_time, end_date_time, is_job, client_prefix, total_bytes
		FROM %s.monitoring_process
		WHERE monitoring_process_id = $1 AND client_prefix = $2
	`, m.schema), id, clientPrefix).Scan(
		&p.MonitoringProcessID,
		&p.ProcessType,
		&p.IntegrationIdentifier,
		&p.ResultStatus,
		&p.StartDateTime,
		&p.EndDateTime,
		&p.IsJob,
		&p.ClientPrefix,
		&p.TotalBytes,
	)
	if err != nil {
		return nil, fmt.Errorf("monitoring: get process: %w", err)
	}

	rows, err := m.pool.Query(ctx, fmt.Sprintf(`
		SELECT id, monitoring_process_id, timestamp, level, message, has_details,
		       id_to_reintegrate, client_prefix, action_name, action_type
		FROM %s.monitoring_line
		WHERE monitoring_process_id = $1
		ORDER BY id
	`, m.schema), id)
	if err != nil {
		return nil, fmt.Errorf("monitoring: get lines: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var l domain.MonitoringLine
		if err := rows.Scan(
			&l.ID,
			&l.MonitoringProcessID,
			&l.Timestamp,
			&l.Level,
			&l.Message,
			&l.HasDetails,
			&l.IDToReintegrate,
			&l.ClientPrefix,
			&l.ActionName,
			&l.ActionType,
		); err != nil {
			return nil, fmt.Errorf("monitoring: scan line: %w", err)
		}
		p.Lines = append(p.Lines, l)
	}

	return p, nil
}

// UpdateTotalBytes increments the total_bytes counter for a monitoring process.
func (m *DBMonitor) UpdateTotalBytes(ctx context.Context, id string, additionalBytes int64) error {
	q := fmt.Sprintf(`
		UPDATE %s.monitoring_process SET total_bytes = total_bytes + $1
		WHERE monitoring_process_id = $2
	`, m.schema)
	_, err := m.pool.Exec(ctx, q, additionalBytes, id)
	if err != nil {
		return fmt.Errorf("monitoring: update total bytes: %w", err)
	}
	return nil
}

// GenerateProcessID generates a monitoring process ID in the format:
// "{TYPE}_{yyyy-MM-dd_HH-mm-ss}.{nanos}"
func GenerateProcessID(processType string, t time.Time) string {
	return fmt.Sprintf("%s_%s.%d",
		processType,
		t.UTC().Format("2006-01-02_15-04-05"),
		t.UTC().Nanosecond(),
	)
}
