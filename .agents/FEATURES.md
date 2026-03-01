# Feature Ideas — Beyond the Core Spec

This file captures potential enhancements and new capabilities that are not part of the core
rewrite spec but are worth building once the base platform is stable.
Each item has a short description and rough implementation notes.

---

## F-01 — Native Action Hot-Reload

**Problem:** Adding a new native Go action currently requires a recompile and redeploy.

**Idea:** Define a plugin interface (`ActionPlugin`) backed by Go's `plugin` package or a gRPC sidecar pattern. Operators can drop a shared library or a containerized sidecar and register new action types without a platform restart.

**Notes:** Go's native plugin system has severe limitations (same Go version, Linux-only). The cleaner path is a gRPC action plugin protocol: define a proto schema for `Execute(actionConfig, context) → (output, signal)` and let third parties implement it as a separate Pod in any language.

---

## F-02 — Workflow Version Diffing (Human-Readable)

**Problem:** The SPEC notes that the `diffs` field was intended for human-readable JSON diffs between workflow versions but the computation code was commented out and never populated.

**Idea:** Implement a structural diff of the action chain between two versions. Use a JSON-Patch (RFC 6902) or a custom tree-diff algorithm. Expose the diff in `GET /workflows/historic/read/{id}` response and in the `POST /{clientPrefix}/workflows/{workflowName}/diff` endpoint.

**Notes:** The `diffs` field exists in the DTO but is transient (never persisted). We can compute and return it on demand without storing it.

---

## F-03 — Prometheus Metrics

**Problem:** The platform has no observable performance metrics.

**Idea:** Expose `GET /metrics` (Prometheus text format) with:
- `workflow_executions_total{client,workflow,status}` — counter
- `workflow_execution_duration_seconds{client,workflow}` — histogram
- `workflow_active{client,workflow}` — gauge
- `action_executions_total{type,status}` — counter (per action type)
- `db_query_duration_seconds{query}` — histogram
- `java_bridge_calls_total{action_type,status}` — counter

**Notes:** Use `prometheus/client_golang`. Keep metrics opt-in via `METRICS_ENABLED=true`.

---

## F-04 — OpenTelemetry Distributed Tracing

**Problem:** Execution spans across HTTP, action chain, Java bridge, and external HTTP calls are invisible in a distributed trace.

**Idea:** Instrument the action chain walker and all external HTTP calls with OpenTelemetry spans. Propagate W3C `traceparent` headers. Export to any OTLP-compatible backend (Jaeger, Grafana Tempo, etc.).

**Notes:** Use `go.opentelemetry.io/otel`. Each action node becomes a child span of the workflow execution span. The Java bridge call is a span boundary — pass trace context in the `Execute` request. Implementation requires adding a `trace_context: string` (W3C `traceparent` value) field to `ExecuteRequest` in `proto/java_executor.proto`.

---

## F-05 — REST Workflow WebSocket / SSE Streaming

**Problem:** Long-running REST workflows hold an HTTP connection open for the full execution duration. This breaks proxies and is incompatible with serverless.

**Idea:** Add an async execution mode:
1. `POST /{clientPrefix}/{workflowName}?async=true` returns HTTP 202 with an `executionId`.
2. `GET /{clientPrefix}/{workflowName}/execution/{executionId}/stream` — Server-Sent Events stream of log lines and final result.
3. `GET /{clientPrefix}/{workflowName}/execution/{executionId}` — poll for status and result.

**Notes:** The monitoring process ID can serve as `executionId`. SSE requires keeping a goroutine alive per subscriber — use a pub/sub channel keyed by monitoring process ID.

---

## F-06 — Workflow Playground / Dry-Run Mode

**Problem:** Testing a workflow against real data requires deploying to staging first.

**Idea:** `POST /{clientPrefix}/workflows/{workflowName}/dryrun` — executes the current staging version with a supplied request body/params but does NOT commit side-effects (no DB writes, no FTP, no email, no external HTTP calls — all external actions return mocked responses). Returns full execution trace with per-action inputs and outputs.

**Notes:** Java bridge would need a `dry_run: bool` field added to `ExecuteRequest` in `proto/java_executor.proto` (and stubs regenerated) when this feature is implemented.

---

## F-07 — Action Chain Visual Debugger API

**Problem:** Debugging a complex nested action chain is opaque without tooling.

**Idea:** Expose `GET /{clientPrefix}/workflows/{workflowName}/graph` — returns the action chain as a DAG (directed acyclic graph) JSON suitable for rendering in a UI. Each node includes: `actionName`, `actionType`, `next`, `alternative`, `disabled`, `javaOnly` flag.

**Notes:** Walk the chain at read time and produce a `[]ActionNode` with explicit `nextId`/`alternativeId` references. This is a pure read operation — no execution needed.

---

## F-08 — Per-Tenant Rate Limiting

**Problem:** A single noisy tenant can saturate the platform and degrade other tenants.

**Idea:** Per-`clientPrefix` rate limiting on REST workflow execution:
- Configurable `rps` (requests per second) and `burst` per tenant.
- Limits stored in the `keyvalue` table under reserved keys `rate_limit.rps` and `rate_limit.burst`.
- Use `golang.org/x/time/rate` token bucket per tenant, loaded lazily and cached.
- Return HTTP 429 with `Retry-After` header when exceeded.

---

## F-09 — Credential Rotation Webhook

**Problem:** Rotating a credential (e.g. API key, password) requires a manual update in the UI. If the platform could listen for rotation events, it could update automatically.

**Idea:** `POST /{clientPrefix}/credentials/{credentialName}/rotate` — accepts a new plaintext credential value, encrypts it, updates the DB, and emits an `API_OPERATION` event. Optionally, integrate with AWS Secrets Manager rotation Lambda by adding a webhook adapter that translates the rotation event into this endpoint call.

---

## F-10 — Workflow Execution Replay

**Problem:** When a workflow fails and `urlreintegrate` is called, the re-trigger is external. There is no built-in "replay this execution with the same inputs" capability.

**Idea:** Store the raw inbound HTTP body/params in the monitoring record (opt-in, controlled by a `store_input = 'S'` keyValue on the workflow). Expose `POST /{clientPrefix}/monitoring/{executionId}/replay` — re-runs the workflow with the stored inputs.

**Notes:** Sensitive input data should be encrypted at rest using `internal/crypto`. Replay is only available for `ERROR` and `CANCELLED` final statuses.

---

## F-11 — Multi-Region Execution Routing

**Problem:** The platform is single-region. Workflows targeting external APIs in other regions suffer high latency.

**Idea:** Add a `region` field to the workflow (stored in `keyvalue`). Executor pool names are extended: `{poolName}.{region}`. Regional executor pools register with region-tagged pool names and tenants are routed to the appropriate regional pool.

**Notes:** This requires coordination with the executor pool routing design. Document as a future architecture option — do not implement until the base platform is stable.

---

## F-12 — Workflow Dependency Graph (Chaining Workflows)

**Problem:** There is no first-class way to invoke one workflow from within another workflow (you can only call the external HTTP endpoint via `WebServiceRestAction`).

**Idea:** Add a native `InvokeWorkflowAction` that calls another workflow by name within the same tenant, passing context. The sub-workflow's output is returned as this action's output. Supports sync (inline, same goroutine) and async (fire-and-forget) modes.

**Notes:** Recursive invocation must be detected and rejected. Use a depth counter in `ExecutionContext`. Max depth: configurable via `keyvalue`, default 5.

---

## F-13 — Workflow Access Control (RBAC)

**Problem:** The current platform has only tenant-level isolation. Any user with access to a `clientPrefix` can read/write any workflow within that tenant.

**Idea:** Add a `workflow_permission` table mapping `(clientPrefix, workflowName, username, permission)` where `permission` is one of `READ`, `WRITE`, `EXECUTE`. Middleware checks permissions before routing management and execution requests.

**Notes:** Super-admin tenant `"plutao"` bypasses all RBAC. Workflow owners (the `lastModifiedBy` who created it) always have full access. Group-based permissions (from `senior-client-groups` header) should be supported.

---

## F-14 — SOCKET Integration Type — Full Implementation

**Problem:** The SPEC documents `SOCKET` as a trigger type but marks implementation as deferred.

**Idea:** Implement `SocketStarterAction` as a persistent TCP socket listener. Per-tenant socket server instances bind on dynamic ports. The socket lifecycle (connect, send, receive, close) maps to the existing `OpenSocketConnectionAction` / `SendSocketMessageAction` / `ReceiveSocketMessageAction` / `CloseSocketConnectionAction` chain (currently deprecated but still in the spec).

**Notes:** Socket server ports need to be registered and discoverable (store port in `keyvalue`). TLS support is required. This is a significant feature — scope carefully before starting.

---

## F-15 — GraphQL Management API

**Problem:** The REST management API requires many round-trips to build a full workflow view (workflow + keyValues + historic list).

**Idea:** Add an optional GraphQL endpoint at `POST /graphql` (behind a feature flag) that allows clients to query workflows, credentials, parameters, from-to, and monitoring in a single request with field selection and nested queries.

**Notes:** Use `github.com/99designs/gqlgen`. Expose read-only queries only in v1; mutations can come later. This complements, not replaces, the existing REST API.

---

## F-16 — Replace BeanShell with a Maintained Scripting Engine

**Problem:** `ExecuteJavaAction` uses BeanShell as its scripting interpreter. BeanShell has been effectively unmaintained since 2016, has no active security patches, and has limited language support (pre-Java 5 syntax only).

**Idea:** Replace BeanShell in the Java executor with a modern scripting engine. Two viable options:

1. **GraalVM JS (GraalJS):** Runs JavaScript via the GraalVM Polyglot API inside the JVM. Well-maintained, large community, sandboxable via `Context.newBuilder().allowAllAccess(false)`. Scripts would need to be rewritten from BeanShell to JS — breaking change for existing scripts.

2. **Groovy (`GroovyShell`):** JVM-native, Java-like syntax, easier migration from BeanShell. Sandbox via `CompilationCustomizer` (e.g. `SecureASTCustomizer`). Better backward compatibility for existing BeanShell scripts.

**Constraints:**
- This is a **Java executor change only** — the Go app is unaffected.
- Existing `ExecuteJavaAction` scripts stored in workflow definitions must either be auto-migrated or the new engine must support the old syntax.
- The `ExecuteJavaAction` action type name and gRPC contract remain unchanged.

**Notes:** BeanShell is kept in Phase 1. This migration is deferred until the platform is stable and a migration plan for existing scripts is defined.

---

## F-17 — Git-Backed Workflow Version Storage

**Problem:** Workflow version history lives only in the DB (`workflow_historic`). There is no human-readable audit trail, no pull-request-style review flow, and no integration with developer tooling.

**Idea:** Implement a `GitVersionStore` backend for the `VersionStore` interface (see DEVELOPMENT.md — Staging & Versioning section). Each `applyToMain()` call commits the workflow definition as a JSON file to a configured Git repository (GitHub or GitLab). Rollback reads from commit history.

**Implementation Notes:**
- Each workflow maps to a file: `{clientPrefix}/{workflowName}.json`
- Commit message: `"[{clientPrefix}] {workflowName}: {deploy_description}"` with author from `lastModifiedBy`
- Config: `GIT_PROVIDER` (`github`|`gitlab`), `GIT_REPO`, `GIT_BRANCH`, `GIT_TOKEN` env vars
- Use the GitHub/GitLab REST API (not `git` CLI) to avoid requiring git binaries in the container
- The `VersionStore` interface is already defined — this is a drop-in second implementation
- DB versioning (`workflow_historic`) remains active in parallel; Git is additive
- Per-tenant opt-in: enable via a `keyvalue` entry `git.versioning.enabled = S` on the tenant
- `GitVersionStore.GetVersion` returns the definition; the workflow service writes it back to `workflow_staging` only — not directly to main (matching the DB rollback flow)

**Future extension:** Accept PR-style workflow changes: a contributor pushes a JSON file to a branch, the platform detects the push via webhook and creates a staging draft automatically.
