# Development Guide — Project Setup & Conventions

The canonical rules for language, layout, style, and testing.
Follow every decision here strictly. Do not invent patterns that contradict this document.

---

## Language & Runtime

- **Language:** Go 1.26+
- **No ORMs.** All database access uses raw SQL with `pgx/v5` as the PostgreSQL driver.
- **Types are first-class citizens.** Every domain entity MUST have a named Go struct. No `map[string]interface{}` in domain layer (allowed only in the execution context map, which mirrors the Java runtime contract).
- **Error handling:** Always explicit. No `panic` except in `main()` init for fatal misconfiguration. Wrap errors with `fmt.Errorf("context: %w", err)`.
- **HTTP:** Standard library only (`net/http`). Go 1.22+ pattern matching in `http.ServeMux` is sufficient — no third-party routers.

---

## Go Module Name

```
gohnnect.internal/gohnnect
```

This is an internal module name. Do not use a public GitHub URL until the project is ready to be open or published.

---

## Project Layout

```
cmd/
  server/
    main.go              -- entrypoint, wires everything, starts HTTP
internal/
  config/                -- env/flag loading, all config structs
  db/                    -- db connection pool setup, schema resolution
  domain/                -- pure Go types (no DB tags, no HTTP tags)
  repository/            -- all SQL queries; one file per domain entity
  service/               -- business logic; calls repository + external services
  handler/               -- HTTP handlers; one file per resource group
  middleware/            -- auth, tenant resolution, logging middleware
  worker/                -- background goroutines (scheduler, queue dispatcher)
  executor/              -- action chain walker + Java bridge (gRPC)
  crypto/                -- encryption/decryption helpers
  dashboard/             -- built-in dashboard tracking
  monitoring/            -- built-in monitoring storage
  scheduler/             -- built-in CRON scheduler (replaces Quartz)
  queue/                 -- DB-backed execution queue + dispatcher
pkg/
  httpclient/            -- internal service HTTP client
proto/
  java_executor.proto    -- gRPC contract for Java executor pods
migrations/
  *.sql                  -- numbered migration files
```

---

## Configuration

All configuration is loaded from **environment variables** (12-factor). No config files in production.
A `config.Config` struct holds all values. Load using a dedicated `config.Load()` function at startup.

| Env Var | Default | Description |
|---|---|---|
| `SC_URL` | `http://localhost:9000` | Base URL for remaining external inter-service calls (events) |
| `DS_URL` | — | PostgreSQL DSN (e.g. `postgres://user:pass@host:5432/db`) |
| `DS_USERNAME` | — | DB username (alternative to embedding in DSN) |
| `DS_PASSWORD` | — | DB password |
| `CRYPTO_PASSWD` | — | Password used for encrypting credentials and parameters at rest |
| `SENIOR_API_KEY` | — | Key sent as `senior-api-key` on all inter-service HTTP calls |
| `PLATFORM_API_KEY` | — | Static API key for management API auth (empty = auth disabled, dev only) |
| `DEFAULT_SCHEMA` | `` | Override schema derivation (empty = derive from clientPrefix) |
| `SCHEDULE_APPLY_NOW` | `false` | If true, saves immediately apply to main + schedule |
| `QUEUE_POLL_INTERVAL` | `1s` | Dispatcher poll interval for `execution_queue` |
| `PORT` | `8080` | HTTP listen port |
| `LOG_LEVEL` | `info` | Logging verbosity |

---

## Testing

- Unit tests live alongside source files (`_test.go`).
- Integration tests live in `internal/*/testdata/` or `internal/*_integration_test.go`.
- Use `github.com/stretchr/testify` for assertions.
- Use `github.com/jackc/pgx/v5` + `testcontainers-go` for DB integration tests.
- All repository functions must have integration tests against a real PostgreSQL instance (via testcontainers).
- No mocking of the database layer in integration tests.

---

## Code Style & Conventions

- `gofmt` + `goimports` always applied.
- All exported functions/types must have doc comments.
- Keep handlers thin — all business logic in `service/`.
- Keep services free of HTTP concerns (no `net/http` types in service layer).
- Repository functions accept `context.Context` as the first parameter always.
- Use `context.Context` to propagate `clientPrefix`/tenant info — define typed context keys in `internal/middleware/`.
- No global mutable state outside of `main()` init.
- Struct tags: use `json:"camelCase"` to match the Java/API naming convention where required; use `db:"snake_case"` for database column mapping.

---

## Logging

### Application (platform) logging

Use `log/slog` (stdlib, Go 1.21+) with structured JSON output in production. Log level controlled by `LOG_LEVEL` env var. Never log raw credential values or parameter values.

This is the **platform's own operational log** (startup, DB connections, HTTP requests, scheduler ticks, etc.) — it is separate from execution/monitoring logs.

### Execution logging (per-workflow, per-action)

Execution logs are written to `monitoring_line` and `monitoring_line_details` in the database — not to stdout. See DEV-WORKERS.md for the monitoring section.
