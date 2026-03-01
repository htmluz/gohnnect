# Development Guide — Index

This file is an index. All canonical rules are in the split files below.
**Do not write code that contradicts any of these documents.**

| File | Contents |
|---|---|
| [DEV-PROJECT.md](DEV-PROJECT.md) | Language, Go module, project layout, config env vars, testing, code style, logging |
| [DEV-DATABASE.md](DEV-DATABASE.md) | Driver (`pgx/v5`), schema resolution, migrations, query conventions |
| [DEV-DOMAIN.md](DEV-DOMAIN.md) | All domain type definitions (Go structs, constants) |
| [DEV-HTTP.md](DEV-HTTP.md) | Router, auth surfaces, tenant resolution, response format |
| [DEV-EXECUTOR.md](DEV-EXECUTOR.md) | Action chain executor, Java bridge (gRPC), executor pool, proto contract, compile validation |
| [DEV-WORKERS.md](DEV-WORKERS.md) | Execution queue, built-in scheduler, monitoring, dashboard, staging/versioning, failure handling |
| [DEV-CRYPTO.md](DEV-CRYPTO.md) | Encryption (AES-256-GCM), events subsystem, export/import |

## Quick Reference — Key Decisions

- **Language:** Go 1.26+, no ORMs, `pgx/v5`, stdlib `net/http` only
- **Module:** `gohnnect.internal/gohnnect`
- **No external broker** — DB-backed queue (`execution_queue` table)
- **No external Quartz** — built-in scheduler (`job_schedule` table)
- **No external monitoring service** — built-in (`monitoring_process`, `monitoring_line`)
- **Java executor** — separate Kubernetes Pods, gRPC contract in `proto/java_executor.proto`
- **Crypto:** AES-256-GCM via `CRYPTO_PASSWD` env var (not Jasypt)
- **Tenant schema:** `SchemaFromClientPrefix()` — strip after first `-`, replace `.` with `_`, lowercase
- **Auth:** `X-API-Key` header (`PLATFORM_API_KEY` env); `/common/` prefix is no-auth; `"plutao"` is super-admin
