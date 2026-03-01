package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// MonitoringRepo handles CRUD for monitoring_process, monitoring_line, and monitoring_line_details.
type MonitoringRepo struct {
	pool *pgxpool.Pool
}

// NewMonitoringRepo creates a MonitoringRepo.
func NewMonitoringRepo(pool *pgxpool.Pool) *MonitoringRepo {
	return &MonitoringRepo{pool: pool}
}

// CreateProcess inserts a new monitoring process record.
func (r *MonitoringRepo) CreateProcess(ctx context.Context, schema string, p *domain.MonitoringProcess) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.monitoring_process
			(monitoring_process_id, process_type, integration_identifier, result_status,
			 start_date_time, end_date_time, is_job, client_prefix, total_bytes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, schema)
	_, err := r.pool.Exec(ctx, q,
		p.MonitoringProcessID, p.ProcessType, p.IntegrationIdentifier, p.ResultStatus,
		p.StartDateTime, p.EndDateTime, p.IsJob, p.ClientPrefix, p.TotalBytes,
	)
	if err != nil {
		return fmt.Errorf("monitoring.CreateProcess: %w", err)
	}
	return nil
}

// FinishProcess updates the status and end time of a monitoring process.
func (r *MonitoringRepo) FinishProcess(ctx context.Context, schema, id string, status domain.MonitoringStatus, endTime time.Time) error {
	q := fmt.Sprintf(`
		UPDATE %s.monitoring_process SET result_status=$1, end_date_time=$2
		WHERE monitoring_process_id=$3
	`, schema)
	_, err := r.pool.Exec(ctx, q, status, endTime, id)
	if err != nil {
		return fmt.Errorf("monitoring.FinishProcess: %w", err)
	}
	return nil
}

// AddLine inserts a log line and returns its generated ID.
func (r *MonitoringRepo) AddLine(ctx context.Context, schema string, line *domain.MonitoringLine) (int64, error) {
	msg := line.Message
	if len(msg) > domain.MaxMessageBytes {
		msg = msg[:domain.MaxMessageBytes-14] + "...[truncated]"
	}

	q := fmt.Sprintf(`
		INSERT INTO %s.monitoring_line
			(monitoring_process_id, timestamp, level, message, has_details,
			 id_to_reintegrate, client_prefix, action_name, action_type)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING id
	`, schema)

	var id int64
	err := r.pool.QueryRow(ctx, q,
		line.MonitoringProcessID, line.Timestamp, line.Level, msg, line.HasDetails,
		line.IDToReintegrate, line.ClientPrefix, line.ActionName, line.ActionType,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("monitoring.AddLine: %w", err)
	}
	return id, nil
}

// AddDetails stores the large details blob for a monitoring line.
func (r *MonitoringRepo) AddDetails(ctx context.Context, schema string, lineID int64, details map[string]any) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.monitoring_line_details (line_id, details) VALUES ($1,$2)
		ON CONFLICT (line_id) DO UPDATE SET details = EXCLUDED.details
	`, schema)
	_, err := r.pool.Exec(ctx, q, lineID, details)
	if err != nil {
		return fmt.Errorf("monitoring.AddDetails: %w", err)
	}
	return nil
}

// GetProcess retrieves a monitoring process and its lines.
func (r *MonitoringRepo) GetProcess(ctx context.Context, schema, clientPrefix, id string) (*domain.MonitoringProcess, error) {
	q := fmt.Sprintf(`
		SELECT monitoring_process_id, process_type, integration_identifier, result_status,
		       start_date_time, end_date_time, is_job, client_prefix, total_bytes
		FROM %s.monitoring_process
		WHERE monitoring_process_id = $1 AND client_prefix = $2
	`, schema)

	p := &domain.MonitoringProcess{}
	err := r.pool.QueryRow(ctx, q, id, clientPrefix).Scan(
		&p.MonitoringProcessID, &p.ProcessType, &p.IntegrationIdentifier, &p.ResultStatus,
		&p.StartDateTime, &p.EndDateTime, &p.IsJob, &p.ClientPrefix, &p.TotalBytes,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("monitoring.GetProcess: %w", err)
	}

	linesQ := fmt.Sprintf(`
		SELECT id, monitoring_process_id, timestamp, level, message, has_details,
		       id_to_reintegrate, client_prefix, action_name, action_type
		FROM %s.monitoring_line
		WHERE monitoring_process_id = $1
		ORDER BY id
	`, schema)

	rows, err := r.pool.Query(ctx, linesQ, id)
	if err != nil {
		return nil, fmt.Errorf("monitoring.GetProcess: query lines: %w", err)
	}
	defer rows.Close()

	var lineIDsWithDetails []int64
	for rows.Next() {
		var l domain.MonitoringLine
		if err := rows.Scan(
			&l.ID, &l.MonitoringProcessID, &l.Timestamp, &l.Level, &l.Message,
			&l.HasDetails, &l.IDToReintegrate, &l.ClientPrefix, &l.ActionName, &l.ActionType,
		); err != nil {
			return nil, fmt.Errorf("monitoring.GetProcess: scan line: %w", err)
		}
		if l.HasDetails {
			lineIDsWithDetails = append(lineIDsWithDetails, l.ID)
		}
		p.Lines = append(p.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("monitoring.GetProcess: rows err: %w", err)
	}

	if len(lineIDsWithDetails) > 0 {
		detailsQ := fmt.Sprintf(`
			SELECT line_id, details FROM %s.monitoring_line_details
			WHERE line_id = ANY($1)
		`, schema)
		detailsRows, err := r.pool.Query(ctx, detailsQ, lineIDsWithDetails)
		if err != nil {
			return nil, fmt.Errorf("monitoring.GetProcess: query details: %w", err)
		}
		defer detailsRows.Close()

		detailsMap := make(map[int64]map[string]any)
		for detailsRows.Next() {
			var lineID int64
			var details map[string]any
			if err := detailsRows.Scan(&lineID, &details); err != nil {
				return nil, fmt.Errorf("monitoring.GetProcess: scan details: %w", err)
			}
			detailsMap[lineID] = details
		}

		for i := range p.Lines {
			if d, ok := detailsMap[p.Lines[i].ID]; ok {
				p.Lines[i].Details = d
			}
		}
	}

	return p, nil
}

// ListProcesses returns monitoring processes for a client, ordered newest first.
func (r *MonitoringRepo) ListProcesses(ctx context.Context, schema, clientPrefix string, limit, offset int) ([]domain.MonitoringProcess, error) {
	q := fmt.Sprintf(`
		SELECT monitoring_process_id, process_type, integration_identifier, result_status,
		       start_date_time, end_date_time, is_job, client_prefix, total_bytes
		FROM %s.monitoring_process
		WHERE client_prefix = $1
		ORDER BY start_date_time DESC
		LIMIT $2 OFFSET $3
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("monitoring.ListProcesses: %w", err)
	}
	defer rows.Close()

	var result []domain.MonitoringProcess
	for rows.Next() {
		var p domain.MonitoringProcess
		if err := rows.Scan(
			&p.MonitoringProcessID, &p.ProcessType, &p.IntegrationIdentifier, &p.ResultStatus,
			&p.StartDateTime, &p.EndDateTime, &p.IsJob, &p.ClientPrefix, &p.TotalBytes,
		); err != nil {
			return nil, fmt.Errorf("monitoring.ListProcesses: scan: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// UpdateTotalBytes increments total_bytes for a monitoring process.
func (r *MonitoringRepo) UpdateTotalBytes(ctx context.Context, schema, id string, additionalBytes int64) error {
	q := fmt.Sprintf(`
		UPDATE %s.monitoring_process SET total_bytes = total_bytes + $1
		WHERE monitoring_process_id = $2
	`, schema)
	_, err := r.pool.Exec(ctx, q, additionalBytes, id)
	if err != nil {
		return fmt.Errorf("monitoring.UpdateTotalBytes: %w", err)
	}
	return nil
}

// ListProcessesByWorkflow returns monitoring processes for a specific workflow, ordered newest first.
func (r *MonitoringRepo) ListProcessesByWorkflow(ctx context.Context, schema, clientPrefix, workflow string, limit, offset int) ([]domain.MonitoringProcess, error) {
	integrationIdentifier := fmt.Sprintf("%s/%s", clientPrefix, workflow)
	q := fmt.Sprintf(`
		SELECT monitoring_process_id, process_type, integration_identifier, result_status,
		       start_date_time, end_date_time, is_job, client_prefix, total_bytes
		FROM %s.monitoring_process
		WHERE client_prefix = $1 AND integration_identifier = $2
		ORDER BY start_date_time DESC
		LIMIT $3 OFFSET $4
	`, schema)

	rows, err := r.pool.Query(ctx, q, clientPrefix, integrationIdentifier, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("monitoring.ListProcessesByWorkflow: %w", err)
	}
	defer rows.Close()

	var result []domain.MonitoringProcess
	for rows.Next() {
		var p domain.MonitoringProcess
		if err := rows.Scan(
			&p.MonitoringProcessID, &p.ProcessType, &p.IntegrationIdentifier, &p.ResultStatus,
			&p.StartDateTime, &p.EndDateTime, &p.IsJob, &p.ClientPrefix, &p.TotalBytes,
		); err != nil {
			return nil, fmt.Errorf("monitoring.ListProcessesByWorkflow: scan: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
