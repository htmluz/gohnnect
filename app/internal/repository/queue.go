package repository

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// QueueRepo handles the execution_queue table.
type QueueRepo struct {
	pool      *pgxpool.Pool
	claimedBy string // identity of this Go instance (hostname / pod name)
}

// NewQueueRepo creates a QueueRepo.
func NewQueueRepo(pool *pgxpool.Pool) *QueueRepo {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "gohnnect"
	}
	return &QueueRepo{pool: pool, claimedBy: hostname}
}

// Enqueue inserts a new item into the execution queue.
func (r *QueueRepo) Enqueue(ctx context.Context, schema string, item *domain.ExecutionQueueItem) error {
	item.CreatedAt = time.Now().UTC()
	if item.ScheduledAt.IsZero() {
		item.ScheduledAt = item.CreatedAt
	}
	if item.PoolName == "" {
		item.PoolName = domain.DefaultRoutingKey
	}
	if item.MaxAttempts < 1 {
		item.MaxAttempts = 1
	}

	q := fmt.Sprintf(`
		INSERT INTO %s.execution_queue
			(client_prefix, workflow_name, integration_type, payload, pool_name,
			 status, attempts, max_attempts, scheduled_at, created_at)
		VALUES ($1,$2,$3,$4,$5,'PENDING',0,$6,$7,$8)
		RETURNING id
	`, schema)

	err := r.pool.QueryRow(ctx, q,
		item.ClientPrefix, item.WorkflowName, item.IntegrationType, item.Payload,
		item.PoolName, item.MaxAttempts, item.ScheduledAt, item.CreatedAt,
	).Scan(&item.ID)
	if err != nil {
		return fmt.Errorf("queue.Enqueue: %w", err)
	}
	return nil
}

// ClaimBatch claims up to batchSize PENDING rows for this instance.
// Uses SELECT FOR UPDATE SKIP LOCKED for safe concurrent workers.
func (r *QueueRepo) ClaimBatch(ctx context.Context, schema string, batchSize int) ([]domain.ExecutionQueueItem, error) {
	now := time.Now().UTC()
	q := fmt.Sprintf(`
		WITH claimed AS (
			SELECT id FROM %s.execution_queue
			WHERE status = 'PENDING' AND scheduled_at <= $1
			ORDER BY scheduled_at
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE %s.execution_queue
		SET status = 'RUNNING', claimed_at = $3, claimed_by = $4, attempts = attempts + 1
		WHERE id IN (SELECT id FROM claimed)
		RETURNING id, client_prefix, workflow_name, integration_type, payload,
		          pool_name, status, attempts, max_attempts, scheduled_at,
		          claimed_at, claimed_by, completed_at, created_at
	`, schema, schema)

	rows, err := r.pool.Query(ctx, q, now, batchSize, now, r.claimedBy)
	if err != nil {
		return nil, fmt.Errorf("queue.ClaimBatch: %w", err)
	}
	defer rows.Close()

	var result []domain.ExecutionQueueItem
	for rows.Next() {
		var item domain.ExecutionQueueItem
		if err := rows.Scan(
			&item.ID, &item.ClientPrefix, &item.WorkflowName, &item.IntegrationType,
			&item.Payload, &item.PoolName, &item.Status, &item.Attempts, &item.MaxAttempts,
			&item.ScheduledAt, &item.ClaimedAt, &item.ClaimedBy, &item.CompletedAt, &item.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("queue.ClaimBatch: scan: %w", err)
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// MarkDone marks a queue item as DONE.
func (r *QueueRepo) MarkDone(ctx context.Context, schema string, id int64) error {
	now := time.Now().UTC()
	q := fmt.Sprintf(`
		UPDATE %s.execution_queue SET status = 'DONE', completed_at = $1 WHERE id = $2
	`, schema)
	_, err := r.pool.Exec(ctx, q, now, id)
	if err != nil {
		return fmt.Errorf("queue.MarkDone: %w", err)
	}
	return nil
}

// MarkFailed marks a queue item as FAILED.
func (r *QueueRepo) MarkFailed(ctx context.Context, schema string, id int64) error {
	now := time.Now().UTC()
	q := fmt.Sprintf(`
		UPDATE %s.execution_queue SET status = 'FAILED', completed_at = $1 WHERE id = $2
	`, schema)
	_, err := r.pool.Exec(ctx, q, now, id)
	if err != nil {
		return fmt.Errorf("queue.MarkFailed: %w", err)
	}
	return nil
}

// RequeueIfRetriable resets a RUNNING item back to PENDING if attempts < max_attempts,
// otherwise marks it FAILED.
func (r *QueueRepo) RequeueIfRetriable(ctx context.Context, schema string, id int64) error {
	q := fmt.Sprintf(`
		UPDATE %s.execution_queue
		SET status = CASE WHEN attempts < max_attempts THEN 'PENDING' ELSE 'FAILED' END,
		    scheduled_at = CASE WHEN attempts < max_attempts THEN now() + interval '5 seconds' ELSE scheduled_at END,
		    completed_at = CASE WHEN attempts >= max_attempts THEN now() ELSE NULL END
		WHERE id = $1
	`, schema)
	_, err := r.pool.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("queue.RequeueIfRetriable: %w", err)
	}
	return nil
}

// GetByID retrieves a single queue item.
func (r *QueueRepo) GetByID(ctx context.Context, schema string, id int64) (*domain.ExecutionQueueItem, error) {
	q := fmt.Sprintf(`
		SELECT id, client_prefix, workflow_name, integration_type, payload,
		       pool_name, status, attempts, max_attempts, scheduled_at,
		       claimed_at, claimed_by, completed_at, created_at
		FROM %s.execution_queue WHERE id = $1
	`, schema)

	item := &domain.ExecutionQueueItem{}
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&item.ID, &item.ClientPrefix, &item.WorkflowName, &item.IntegrationType,
		&item.Payload, &item.PoolName, &item.Status, &item.Attempts, &item.MaxAttempts,
		&item.ScheduledAt, &item.ClaimedAt, &item.ClaimedBy, &item.CompletedAt, &item.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("queue.GetByID: %w", err)
	}
	return item, nil
}
