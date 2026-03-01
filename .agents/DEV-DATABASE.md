# Development Guide — Database

Canonical rules for all database access in this project.
Follow every decision here strictly. Do not invent patterns that contradict this document.

---

## Driver

Use `github.com/jackc/pgx/v5` with `pgx/v5/stdlib` for `database/sql` compatibility.
Connection pool: `pgxpool` with sensible defaults (max 25 connections).

---

## Schema Resolution

Every query targets a per-tenant schema derived from `clientPrefix`:

```go
func SchemaFromClientPrefix(clientPrefix string) string {
    schema := clientPrefix
    if idx := strings.Index(schema, "-"); idx != -1 {
        schema = schema[:idx]
    }
    schema = strings.ReplaceAll(schema, ".", "_")
    return strings.ToLower(schema)
}
```

If `DEFAULT_SCHEMA` env var is non-empty, it overrides this for all tenants.

All SQL identifiers are schema-qualified: use `<schema>.<table>` in every query. Prefer explicit schema qualification over `SET search_path`.

---

## Migrations

Use `golang-migrate/migrate/v4` with embedded SQL files (`//go:embed migrations/*.sql`).
Migrations run at startup before accepting traffic.
File naming: `001_description.sql`, `002_description.sql` (sequential integer prefix, no Flyway syntax required).
Keep migrations simple: plain `CREATE TABLE IF NOT EXISTS` and `ALTER TABLE`. No stored procedures, no complex PL/pgSQL, no triggers in migrations.

---

## Query Style

- Use named parameters with `pgx` where possible.
- Scan into typed structs, never into `map[string]interface{}`.
- Use `pgx/v5/pgxpool.Pool` directly for all queries.
- Transactions: use `pool.BeginTx(ctx, pgx.TxOptions{})` and always defer rollback.
- No query building via string concatenation for user-supplied data — always use parameterized queries.
- Repository functions always accept `context.Context` as the first parameter.
