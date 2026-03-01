package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/domain"
)

// ExecutorRepo handles CRUD for executor_pool, executor_registry, and executor_tenant_pool.
type ExecutorRepo struct {
	pool *pgxpool.Pool
}

// NewExecutorRepo creates an ExecutorRepo.
// Note: executor tables are in the public schema (not per-tenant), so schema is passed explicitly.
func NewExecutorRepo(pool *pgxpool.Pool) *ExecutorRepo {
	return &ExecutorRepo{pool: pool}
}

// RegisterExecutor upserts a pod address + pool_name into executor_registry.
func (r *ExecutorRepo) RegisterExecutor(ctx context.Context, schema, address, poolName string) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.executor_registry (address, pool_name, status, registered_at, last_seen)
		VALUES ($1, $2, 'HEALTHY', now(), now())
		ON CONFLICT (address) DO UPDATE
		SET pool_name = EXCLUDED.pool_name,
		    status = 'HEALTHY',
		    last_seen = now()
	`, schema)
	_, err := r.pool.Exec(ctx, q, address, poolName)
	if err != nil {
		return fmt.Errorf("executor.RegisterExecutor: %w", err)
	}
	return nil
}

// MetricsPushParams carries the metrics values from an executor push.
type MetricsPushParams struct {
	Address          string
	PoolName         string
	Status           domain.ExecutorStatus
	CPUPercent       float64
	MemoryUsedBytes  int64
	MemoryLimitBytes int64
	JVMHeapUsed      int64
	JVMHeapMax       int64
	ThreadCount      int
}

// UpdateMetrics updates the metrics snapshot and last_seen for an executor.
func (r *ExecutorRepo) UpdateMetrics(ctx context.Context, schema string, p MetricsPushParams) error {
	now := time.Now().UTC()
	q := fmt.Sprintf(`
		UPDATE %s.executor_registry
		SET pool_name = $1, status = $2, last_seen = $3, metrics_updated_at = $3,
		    cpu_percent = $4, memory_used_bytes = $5, memory_limit_bytes = $6,
		    jvm_heap_used = $7, jvm_heap_max = $8, thread_count = $9
		WHERE address = $10
	`, schema)
	ct, err := r.pool.Exec(ctx, q,
		p.PoolName, p.Status, now,
		p.CPUPercent, p.MemoryUsedBytes, p.MemoryLimitBytes,
		p.JVMHeapUsed, p.JVMHeapMax, p.ThreadCount,
		p.Address,
	)
	if err != nil {
		return fmt.Errorf("executor.UpdateMetrics: %w", err)
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkUnhealthy sets the status of an executor to UNHEALTHY.
func (r *ExecutorRepo) MarkUnhealthy(ctx context.Context, schema, address string) error {
	q := fmt.Sprintf(`UPDATE %s.executor_registry SET status = 'UNHEALTHY' WHERE address = $1`, schema)
	_, err := r.pool.Exec(ctx, q, address)
	if err != nil {
		return fmt.Errorf("executor.MarkUnhealthy: %w", err)
	}
	return nil
}

// EvictStale marks executors as UNHEALTHY if their last_seen is older than the given duration.
func (r *ExecutorRepo) EvictStale(ctx context.Context, schema string, olderThan time.Duration) error {
	threshold := time.Now().Add(-olderThan)
	q := fmt.Sprintf(`
		UPDATE %s.executor_registry SET status = 'UNHEALTHY'
		WHERE last_seen < $1 AND status != 'UNHEALTHY'
	`, schema)
	_, err := r.pool.Exec(ctx, q, threshold)
	if err != nil {
		return fmt.Errorf("executor.EvictStale: %w", err)
	}
	return nil
}

// ListHealthyByPool returns all HEALTHY executors for a pool.
func (r *ExecutorRepo) ListHealthyByPool(ctx context.Context, schema, poolName string) ([]domain.ExecutorRegistry, error) {
	q := fmt.Sprintf(`
		SELECT id, address, pool_name, status, last_seen, registered_at,
		       COALESCE(cpu_percent, 0), COALESCE(memory_used_bytes, 0), COALESCE(memory_limit_bytes, 0),
		       COALESCE(jvm_heap_used, 0), COALESCE(jvm_heap_max, 0), COALESCE(thread_count, 0), metrics_updated_at
		FROM %s.executor_registry
		WHERE pool_name = $1 AND status = 'HEALTHY'
		ORDER BY registered_at
	`, schema)

	rows, err := r.pool.Query(ctx, q, poolName)
	if err != nil {
		return nil, fmt.Errorf("executor.ListHealthyByPool: %w", err)
	}
	defer rows.Close()

	return scanExecutors(rows)
}

// ListAll returns all executor registrations.
func (r *ExecutorRepo) ListAll(ctx context.Context, schema string) ([]domain.ExecutorRegistry, error) {
	q := fmt.Sprintf(`
		SELECT id, address, pool_name, status, last_seen, registered_at,
		       COALESCE(cpu_percent, 0), COALESCE(memory_used_bytes, 0), COALESCE(memory_limit_bytes, 0),
		       COALESCE(jvm_heap_used, 0), COALESCE(jvm_heap_max, 0), COALESCE(thread_count, 0), metrics_updated_at
		FROM %s.executor_registry
		ORDER BY pool_name, registered_at
	`, schema)

	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("executor.ListAll: %w", err)
	}
	defer rows.Close()

	return scanExecutors(rows)
}

// GetPoolForTenant returns the pool name assigned to a tenant, defaulting to "community".
func (r *ExecutorRepo) GetPoolForTenant(ctx context.Context, schema, clientPrefix string) (string, error) {
	q := fmt.Sprintf(`SELECT pool_name FROM %s.executor_tenant_pool WHERE client_prefix = $1`, schema)
	var poolName string
	err := r.pool.QueryRow(ctx, q, clientPrefix).Scan(&poolName)
	if err != nil {
		if err == pgx.ErrNoRows {
			return domain.DefaultRoutingKey, nil
		}
		return "", fmt.Errorf("executor.GetPoolForTenant: %w", err)
	}
	return poolName, nil
}

// AssignTenantToPool upserts a tenant → pool assignment.
func (r *ExecutorRepo) AssignTenantToPool(ctx context.Context, schema, clientPrefix, poolName string) error {
	q := fmt.Sprintf(`
		INSERT INTO %s.executor_tenant_pool (client_prefix, pool_name)
		VALUES ($1,$2)
		ON CONFLICT (client_prefix) DO UPDATE SET pool_name = EXCLUDED.pool_name
	`, schema)
	_, err := r.pool.Exec(ctx, q, clientPrefix, poolName)
	if err != nil {
		return fmt.Errorf("executor.AssignTenantToPool: %w", err)
	}
	return nil
}

// ListPools returns all executor pools.
func (r *ExecutorRepo) ListPools(ctx context.Context, schema string) ([]domain.ExecutorPool, error) {
	q := fmt.Sprintf(`
		SELECT pool_name, pool_dns_name, description, created_at
		FROM %s.executor_pool
		ORDER BY pool_name
	`, schema)

	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("executor.ListPools: %w", err)
	}
	defer rows.Close()

	var result []domain.ExecutorPool
	for rows.Next() {
		var p domain.ExecutorPool
		if err := rows.Scan(&p.PoolName, &p.PoolDNSName, &p.Description, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("executor.ListPools: scan: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func scanExecutors(rows pgx.Rows) ([]domain.ExecutorRegistry, error) {
	var result []domain.ExecutorRegistry
	for rows.Next() {
		var e domain.ExecutorRegistry
		if err := rows.Scan(
			&e.ID, &e.Address, &e.PoolName, &e.Status, &e.LastSeen, &e.RegisteredAt,
			&e.CPUPercent, &e.MemoryUsedBytes, &e.MemoryLimitBytes,
			&e.JVMHeapUsed, &e.JVMHeapMax, &e.ThreadCount, &e.MetricsUpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("executor: scan: %w", err)
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
