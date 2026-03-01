package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gohnnect.internal/gohnnect/internal/executor"
)

// DatabaseConnector is the interface that DB actions use to obtain connections
// to external databases. This is satisfied by service.ExternalDBConnector
// via an adapter in the wiring layer.
type DatabaseConnector interface {
	// Query executes a SELECT and returns rows as []map[string]any.
	Query(ctx context.Context, clientPrefix, tenant, sql string) ([]map[string]any, error)
	// Exec executes a DML statement and returns the number of affected rows.
	Exec(ctx context.Context, clientPrefix, tenant, sql string) (int64, error)
	// ExecReturningKeys executes a DML statement and returns generated keys.
	ExecReturningKeys(ctx context.Context, clientPrefix, tenant, sql string) (map[string]any, error)
}

// dbActionConfig is the shared config for all 4 database actions.
type dbActionConfig struct {
	Tenant string `json:"tenant"`
	Query  string `json:"query"`
}

// -- ExecuteQueryDatabaseAction -----------------------------------------------
// Executes a SELECT query and returns []map[string]any (all rows).
// Rejects INSERT/UPDATE/DELETE/MERGE statements.

type executeQueryDatabaseAction struct {
	deps *Deps
}

func (a *executeQueryDatabaseAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg dbActionConfig
	if err := parseConfig(config, &cfg); err != nil {
		return nil, fmt.Errorf("ExecuteQueryDatabaseAction: bad config: %w", err)
	}
	if cfg.Tenant == "" {
		return nil, fmt.Errorf("Configuration error: Database not set")
	}
	if a.deps.DBConnector == nil {
		return nil, fmt.Errorf("ExecuteQueryDatabaseAction: database connector not configured")
	}

	// SQL guard: reject DML statements.
	if isDMLStatement(cfg.Query) {
		return nil, fmt.Errorf("The SQL command (insert/update/delete/merge) is not permitted in this action. Instead, use ExecuteTransactionQueryDatabaseAction")
	}

	cp := clientPrefix(execCtx)
	rows, err := a.deps.DBConnector.Query(ctx, cp, cfg.Tenant, cfg.Query)
	if err != nil {
		return nil, fmt.Errorf("ExecuteQueryDatabaseAction: %w", err)
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return rows, nil
}

// -- ExecuteQuerySingleLineDatabaseAction -------------------------------------
// Executes a SELECT query and returns only the first row (map[string]any) or nil.

type executeQuerySingleLineDatabaseAction struct {
	deps *Deps
}

func (a *executeQuerySingleLineDatabaseAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg dbActionConfig
	if err := parseConfig(config, &cfg); err != nil {
		return nil, fmt.Errorf("ExecuteQuerySingleLineDatabaseAction: bad config: %w", err)
	}
	if cfg.Tenant == "" {
		return nil, fmt.Errorf("Configuration error: Database not set")
	}
	if a.deps.DBConnector == nil {
		return nil, fmt.Errorf("ExecuteQuerySingleLineDatabaseAction: database connector not configured")
	}

	if isDMLStatement(cfg.Query) {
		return nil, fmt.Errorf("The SQL command (insert/update/delete/merge) is not permitted in this action. Instead, use ExecuteTransactionQueryDatabaseAction")
	}

	cp := clientPrefix(execCtx)
	rows, err := a.deps.DBConnector.Query(ctx, cp, cfg.Tenant, cfg.Query)
	if err != nil {
		return nil, fmt.Errorf("ExecuteQuerySingleLineDatabaseAction: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows[0], nil
}

// -- ExecuteTransactionQueryDatabaseAction ------------------------------------
// Executes a DML statement (INSERT/UPDATE/DELETE/MERGE) and returns affected row count.

type executeTransactionQueryDatabaseAction struct {
	deps *Deps
}

func (a *executeTransactionQueryDatabaseAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg dbActionConfig
	if err := parseConfig(config, &cfg); err != nil {
		return nil, fmt.Errorf("ExecuteTransactionQueryDatabaseAction: bad config: %w", err)
	}
	if cfg.Tenant == "" {
		return nil, fmt.Errorf("Configuration error: Database not set")
	}
	if a.deps.DBConnector == nil {
		return nil, fmt.Errorf("ExecuteTransactionQueryDatabaseAction: database connector not configured")
	}

	if isSelectStatement(cfg.Query) {
		return nil, fmt.Errorf("The SQL command (select/with) is not permitted in this action. Instead, use ExecuteQueryDatabaseAction")
	}

	cp := clientPrefix(execCtx)
	affected, err := a.deps.DBConnector.Exec(ctx, cp, cfg.Tenant, cfg.Query)
	if err != nil {
		return nil, fmt.Errorf("ExecuteTransactionQueryDatabaseAction: %w", err)
	}
	return affected, nil
}

// -- ExecuteTransactionQueryDatabaseAndReturnIdAction -------------------------
// Executes a DML statement and returns generated keys (map[string]any).

type executeTransactionQueryDatabaseAndReturnIdAction struct {
	deps *Deps
}

func (a *executeTransactionQueryDatabaseAndReturnIdAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg dbActionConfig
	if err := parseConfig(config, &cfg); err != nil {
		return nil, fmt.Errorf("ExecuteTransactionQueryDatabaseAndReturnIdAction: bad config: %w", err)
	}
	if cfg.Tenant == "" {
		return nil, fmt.Errorf("Configuration error: Database not set")
	}
	if a.deps.DBConnector == nil {
		return nil, fmt.Errorf("ExecuteTransactionQueryDatabaseAndReturnIdAction: database connector not configured")
	}

	if isSelectStatement(cfg.Query) {
		return nil, fmt.Errorf("The SQL command (select/with) is not permitted in this action. Instead, use ExecuteQueryDatabaseAction")
	}

	cp := clientPrefix(execCtx)
	keys, err := a.deps.DBConnector.ExecReturningKeys(ctx, cp, cfg.Tenant, cfg.Query)
	if err != nil {
		return nil, fmt.Errorf("ExecuteTransactionQueryDatabaseAndReturnIdAction: %w", err)
	}
	return keys, nil
}

// -- SQL guards ---------------------------------------------------------------

// isDMLStatement returns true if the SQL starts with INSERT, UPDATE, DELETE, or MERGE.
func isDMLStatement(sql string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(sql))
	return strings.HasPrefix(trimmed, "insert") ||
		strings.HasPrefix(trimmed, "update") ||
		strings.HasPrefix(trimmed, "delete") ||
		strings.HasPrefix(trimmed, "merge")
}

// isSelectStatement returns true if the SQL starts with SELECT or WITH.
func isSelectStatement(sql string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(sql))
	return strings.HasPrefix(trimmed, "select") ||
		strings.HasPrefix(trimmed, "with")
}

// registerDatabase registers all 4 database actions.
func registerDatabase(r *executor.ActionRegistry, deps *Deps) {
	r.Register(ActionPrefix+"ExecuteQueryDatabaseAction", &executeQueryDatabaseAction{deps: deps})
	r.Register(ActionPrefix+"ExecuteQuerySingleLineDatabaseAction", &executeQuerySingleLineDatabaseAction{deps: deps})
	r.Register(ActionPrefix+"ExecuteTransactionQueryDatabaseAction", &executeTransactionQueryDatabaseAction{deps: deps})
	r.Register(ActionPrefix+"ExecuteTransactionQueryDatabaseAndReturnIdAction", &executeTransactionQueryDatabaseAndReturnIdAction{deps: deps})
}
