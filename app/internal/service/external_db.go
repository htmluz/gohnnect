// Package service provides the ExternalDBConnector for connecting to external databases
// referenced by workflow DB actions. Currently supports PostgreSQL only.
// TODO: Add MySQL, SQL Server, Oracle driver support.
package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ExternalDBConn wraps a connection to an external database.
// It provides a unified interface regardless of the underlying driver.
type ExternalDBConn struct {
	pool     *pgxpool.Pool
	driver   string
	closeCtx context.Context
}

// Query executes a SELECT query and returns rows as []map[string]any.
func (c *ExternalDBConn) Query(ctx context.Context, sql string) ([]map[string]any, error) {
	rows, err := c.pool.Query(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("external db query: %w", err)
	}
	defer rows.Close()

	fieldDescs := rows.FieldDescriptions()
	var results []map[string]any
	for rows.Next() {
		values, err := rows.Values()
		if err != nil {
			return nil, fmt.Errorf("external db query values: %w", err)
		}
		row := make(map[string]any, len(fieldDescs))
		for i, fd := range fieldDescs {
			row[fd.Name] = values[i]
		}
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("external db query rows: %w", err)
	}
	return results, nil
}

// Exec executes a DML statement and returns the number of rows affected.
func (c *ExternalDBConn) Exec(ctx context.Context, sql string) (int64, error) {
	ct, err := c.pool.Exec(ctx, sql)
	if err != nil {
		return 0, fmt.Errorf("external db exec: %w", err)
	}
	return ct.RowsAffected(), nil
}

// ExecReturningKeys executes a DML statement with RETURNING * and returns generated keys.
func (c *ExternalDBConn) ExecReturningKeys(ctx context.Context, sql string) (map[string]any, error) {
	// For PostgreSQL, we append RETURNING * if the statement doesn't already have it.
	execSQL := sql
	upper := strings.ToUpper(strings.TrimSpace(sql))
	if !strings.Contains(upper, "RETURNING") {
		execSQL = sql + " RETURNING *"
	}

	rows, err := c.pool.Query(ctx, execSQL)
	if err != nil {
		return nil, fmt.Errorf("external db exec returning: %w", err)
	}
	defer rows.Close()

	if rows.Next() {
		fieldDescs := rows.FieldDescriptions()
		values, err := rows.Values()
		if err != nil {
			return nil, fmt.Errorf("external db exec returning values: %w", err)
		}
		result := make(map[string]any, len(fieldDescs))
		for i, fd := range fieldDescs {
			result[fd.Name] = values[i]
		}
		return result, nil
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("external db exec returning rows: %w", err)
	}
	return map[string]any{}, nil
}

// Ping checks that the connection is alive.
func (c *ExternalDBConn) Ping(ctx context.Context) error {
	return c.pool.Ping(ctx)
}

// Close releases the connection pool.
func (c *ExternalDBConn) Close(ctx context.Context) {
	c.pool.Close()
}

// ExternalDBConnector manages connections to external databases.
// Connections are cached by (clientPrefix, tenant) key with timeout-based eviction.
type ExternalDBConnector struct {
	mu    sync.Mutex
	cache map[string]*cachedConn
}

type cachedConn struct {
	conn     *ExternalDBConn
	lastUsed time.Time
	urlHash  string // for invalidation when config changes
}

const (
	connCacheTimeout = 10 * time.Minute
)

// NewExternalDBConnector creates a new connection manager.
func NewExternalDBConnector() *ExternalDBConnector {
	mgr := &ExternalDBConnector{
		cache: make(map[string]*cachedConn),
	}
	return mgr
}

// Connect creates or retrieves a cached connection to an external database.
// classname determines the driver (currently only Postgres/PostgresSSL supported).
// urlConnection is the decrypted connection URL, username/password are from the credential.
func (m *ExternalDBConnector) Connect(ctx context.Context, classname, urlConnection, username, password string) (*ExternalDBConn, error) {
	switch classname {
	case "Postgres", "PostgresSSL":
		return m.connectPostgres(ctx, classname, urlConnection, username, password)
	case "MySql":
		// TODO: Add MySQL driver support (github.com/go-sql-driver/mysql)
		return nil, fmt.Errorf("MySQL driver not yet supported in Go rewrite — use Java bridge")
	case "SQLServer":
		// TODO: Add SQL Server driver support (github.com/microsoft/go-mssqldb)
		return nil, fmt.Errorf("SQL Server driver not yet supported in Go rewrite — use Java bridge")
	case "Oracle":
		// TODO: Add Oracle driver support (github.com/sijms/go-ora/v2)
		return nil, fmt.Errorf("Oracle driver not yet supported in Go rewrite — use Java bridge")
	default:
		return nil, fmt.Errorf("unsupported database driver: %s", classname)
	}
}

// GetCached returns a cached connection if it exists and is still valid.
func (m *ExternalDBConnector) GetCached(clientPrefix, tenant string) *ExternalDBConn {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := clientPrefix + "_" + tenant
	if c, ok := m.cache[key]; ok {
		if time.Since(c.lastUsed) < connCacheTimeout {
			c.lastUsed = time.Now()
			return c.conn
		}
		// Expired — close and remove.
		c.conn.Close(context.Background())
		delete(m.cache, key)
	}
	return nil
}

// PutCached stores a connection in the cache.
func (m *ExternalDBConnector) PutCached(clientPrefix, tenant string, conn *ExternalDBConn) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := clientPrefix + "_" + tenant
	// Close any existing cached connection for this key.
	if existing, ok := m.cache[key]; ok {
		existing.conn.Close(context.Background())
	}
	m.cache[key] = &cachedConn{
		conn:     conn,
		lastUsed: time.Now(),
	}
}

// CloseAll closes all cached connections.
func (m *ExternalDBConnector) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, c := range m.cache {
		c.conn.Close(context.Background())
		delete(m.cache, key)
	}
}

// EvictExpired removes connections that haven't been used within the cache timeout.
func (m *ExternalDBConnector) EvictExpired() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, c := range m.cache {
		if time.Since(c.lastUsed) >= connCacheTimeout {
			c.conn.Close(context.Background())
			delete(m.cache, key)
		}
	}
}

// connectPostgres creates a PostgreSQL connection pool for an external database.
func (m *ExternalDBConnector) connectPostgres(ctx context.Context, classname, urlConnection, username, password string) (*ExternalDBConn, error) {
	// Build the connection string. The urlConnection might be a full DSN or just host:port/dbname.
	// If it's already a postgres:// URL, inject credentials; otherwise build a DSN.
	connStr := urlConnection
	if !strings.HasPrefix(connStr, "postgres://") && !strings.HasPrefix(connStr, "postgresql://") {
		// Assume it's a JDBC-style URL: jdbc:postgresql://host:port/db
		connStr = strings.TrimPrefix(connStr, "jdbc:")
		if !strings.HasPrefix(connStr, "postgres://") && !strings.HasPrefix(connStr, "postgresql://") {
			connStr = "postgres://" + connStr
		}
	}

	// Parse and re-build with credentials.
	cfg, err := pgxpool.ParseConfig(connStr)
	if err != nil {
		return nil, fmt.Errorf("parse postgres URL: %w", err)
	}

	if username != "" {
		cfg.ConnConfig.User = username
	}
	if password != "" {
		cfg.ConnConfig.Password = password
	}

	// Reasonable pool limits for external databases.
	cfg.MaxConns = 5
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 10 * time.Minute

	// PostgresSSL: ensure SSL mode is required.
	if classname == "PostgresSSL" {
		cfg.ConnConfig.RuntimeParams["sslmode"] = "require"
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to external postgres: %w", err)
	}

	// Verify the connection.
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping external postgres: %w", err)
	}

	return &ExternalDBConn{
		pool:   pool,
		driver: classname,
	}, nil
}
