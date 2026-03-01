# Implementation Phases — Progress Tracker

Status key: ✅ Complete | 🔧 Partial | ❌ Not started

---

## Phase 0 — Project Bootstrap ✅

- [x] Initialize Go module (`gohnnect.internal/gohnnect`)
- [x] Set up project directory structure (`cmd/`, `internal/`, `pkg/`, `migrations/`, `proto/`)
- [x] Add core dependencies: `pgx/v5`, `golang-migrate`, `testify`, `google.golang.org/grpc`, `google.golang.org/protobuf`, `github.com/robfig/cron/v3`
- [x] Set up `config.Load()` with all env vars documented in DEVELOPMENT.md (including `QUEUE_POLL_INTERVAL`)
- [x] Set up structured logging with `log/slog`
- [x] Write `GET /health` endpoint: `SELECT 1` DB liveness check + verify at least one `HEALTHY` executor in `executor_registry` for the `community` pool
- [x] Set up `Makefile` with targets: `build`, `test`, `test-integration`, `lint`, `run`, `proto`

---

## Phase 1 — Database Foundation ✅

- [x] Implement `db.SchemaFromClientPrefix()` schema resolution
- [x] Implement connection pool setup with `pgxpool`
- [x] Write migration `001_create_workflow_tables.sql` (`workflow`, `workflow_staging`, `workflow_historic`, `keyvalue`)
- [x] Write migration `002_create_client_table.sql` (`client`)
- [x] Write migration `003_create_credentials_table.sql` (`credential`)
- [x] Write migration `004_create_parameters_table.sql` (`parameters`)
- [x] Write migration `005_create_fromto_table.sql` (`fromto`)
- [x] Write migration `006_create_sequences_table.sql` (`sequences`)
- [x] Write migration `007_create_ai_catalog_table.sql` (`ai_catalog`)
- [x] Write migration `008_create_monitoring_tables.sql` (`monitoring_process`, `monitoring_line`, `monitoring_line_details`)
- [x] Write migration `009_create_dashboard_table.sql` (`dashboard_execution`)
- [x] Write migration `010_create_executor_tables.sql` (`executor_pool`, `executor_registry`, `executor_tenant_pool`)
- [x] Write migration `011_create_queue_table.sql` (`execution_queue`)
- [x] Write migration `012_create_job_schedule_table.sql` (`job_schedule`)
- [x] Write migration `013_create_cruddatabase_table.sql` (`cruddatabase`)
- [x] Wire migrations to run at startup

---

## Phase 2 — Crypto ✅

- [x] Implement AES-256-GCM `Encrypt(plaintext, password string) (string, error)` in `internal/crypto/`
- [x] Implement AES-256-GCM `Decrypt(ciphertext, password string) (string, error)` in `internal/crypto/`
- [x] Write unit tests for round-trip encrypt/decrypt

---

## Phase 3 — Domain Types ✅

- [x] `Workflow`, `WorkflowStaging`, `WorkflowHistoric`, `WorkflowDefinition`
- [x] `KeyValue`
- [x] `Credential`, `CredentialType`
- [x] `Parameter`
- [x] `FromTo`
- [x] `Sequence`
- [x] `Client`
- [x] `AIConfig`, `AIProvider`
- [x] `MonitoringProcess`, `MonitoringLine`, `MonitoringLineDetails`, `MonitoringStatus`
- [x] `LogLevel` (DEBUG / INFO / WARN / ERROR / INHERIT)
- [x] `CompileMessage`, `CompileSeverity`
- [x] `ExecutorPool`, `ExecutorRegistry`, `ExecutorTenantPool`
- [x] `VersionStore` interface, `VersionMeta`, `VersionSummary`
- [x] All flow-control signal types (`ReturnSignal`, `GoToSignal`, `ContinueSignal`, `BreakSignal`, `ValidationErrorSignal`, `CancelledSignal`, `ActionError`)
- [x] `DashboardExecution`, `ExecutionQueueItem`, `JobSchedule`
- [x] `DatabaseConfig` (for `cruddatabase` table)

---

## Phase 4 — Repository Layer ✅

- [x] `repository/workflow.go` — `Create`, `SaveStaging`, `GetByName`, `ListByClient`, `ApplyToMain`, `GetStaging`, `RollbackStaging`, `Delete`, `UpdateFailureCount`, `ResetFailureCount`, `UpsertKeyValue`, `GetKeyValue`, `ListKeyValues`, `DeleteKeyValue`
- [x] `repository/version_store.go` — `DBVersionStore` implementing `VersionStore` interface
- [x] `repository/credential.go` — full CRUD
- [x] `repository/parameter.go` — full CRUD + `GetLogFlags`
- [x] `repository/fromto.go` — full CRUD
- [x] `repository/sequence.go` — `GetNextValue` (atomic), `Get`, `Reset`, `Delete`
- [x] `repository/client.go` — `GetByURLPrefix`, `IsEligibleForScheduling`
- [x] `repository/ai_catalog.go` — full CRUD
- [x] `repository/monitoring.go` — `CreateProcess`, `FinishProcess`, `AddLine`, `AddDetails`, `GetProcess`, `ListProcesses`, `UpdateTotalBytes`
- [x] `repository/dashboard.go` — `RecordStart`, `RecordEnd`, `List`
- [x] `repository/executor.go` — `RegisterExecutor`, `UpdateMetrics`, `MarkUnhealthy`, `EvictStale`, `ListHealthyByPool`, `ListAll`, `GetPoolForTenant`, `AssignTenantToPool`, `ListPools`
- [x] `repository/queue.go` — `Enqueue`, `ClaimBatch`, `MarkDone`, `MarkFailed`, `RequeueIfRetriable`, `GetByID`
- [x] `repository/schedule.go` — `Upsert`, `Deactivate`, `ClaimDue`, `UpdateNextRun`, `ClearPendingRemoval`, `GetByWorkflow`
- [x] `repository/cruddatabase.go` — full CRUD for `DatabaseConfig`

---

## Phase 5 — Internal HTTP Client & Auth Middleware ✅

- [x] `pkg/httpclient/` — `Client.Post`, `Client.Get` with `senior-api-key` header injection
- [x] `internal/middleware/auth.go` — `AuthProvider` interface, `Identity` struct
- [x] `StaticKeyAuthProvider` (reads `PLATFORM_API_KEY`)
- [x] Auth middleware wired to all management routes (skips `/common/`, `/health`, execution routes)
- [x] Events emission: fire-and-forget `POST /common/events` for every CRUD mutation

---

## Phase 6 — HTTP Middleware & Routing ✅

- [x] Tenant resolution middleware: parse `senior-client-prefix` header
- [x] Super-admin bypass for tenant `"plutao"`
- [x] Context injection of `clientPrefix` and `username`
- [x] Request logger middleware
- [x] Panic recovery middleware

---

## Phase 7 — Management API Handlers ✅

- [x] `handler/workflow.go` — List, Get (staging), Create, Save, Delete, Apply, ListHistoric, ReadHistoric, Rollback, Diff, MainDiff
- [x] `handler/credential.go` — full CRUD + internal `/common/credentials/{clientPrefix}/{credentialName}`
- [x] `handler/parameter.go` — full CRUD + internal `/common/{client}/parameter/{parameter}`
- [x] `handler/fromto.go` — full CRUD with Base64 encode/decode on `from` key
- [x] `handler/ai_catalog.go` — CRUD + internal `/common/{clientPrefix}/ai/{hashkey}`
- [x] `handler/executor.go` — list pools, list executors, register, metrics push, tenant pool assign
- [x] `handler/kill.go` — `PUT /kill/{clientPrefix}/{executionId}`
- [x] `handler/monitoring.go` — List, Get
- [x] `handler/exportimport.go` — export/import for workflows, credentials, parameters (9 endpoints)
- [x] `handler/client.go` — Get + scheduling eligibility check
- [x] `handler/sequence.go` — full CRUD routes
- [x] `handler/cruddatabase.go` — full CRUD for database configurations
- [x] `POST /compile` — standalone compile validation endpoint
- [x] `SCHEDULE_APPLY_NOW=true` handling on every staging save (in `service/workflow.go`)

---

## Phase 8 — Action Executor (Native Go Actions) ✅

- [x] `internal/executor/context.go` — `ExecutionContext` type, injector helpers
- [x] `internal/executor/token.go` — `ResolveTokens()` for `#key#` and `#key.subkey#`
- [x] `internal/executor/logresolver.go` — log level resolution
- [x] `internal/executor/cancel.go` — in-flight cancellation registry
- [x] `internal/executor/chain.go` — recursive action chain walker, all flow signals, per-action OTEL spans + metrics
- [x] `internal/executor/actions/flow_control.go` — `LabelAction`, `CommentAction`, `FinalizeExecutionAction`, `ReturnValueAction`, `GoToAction`, `TryCatchAction`, `ForAction`, `ForMapAction`, `NextForExecutionObjectAction`, `FinalizeForExecutionAction`, `ReplaceValueInContextAction`
- [x] `internal/executor/actions/string_ops.go` — 13 string actions including `GenerateHashMD5FromString`
- [x] `internal/executor/actions/data_conversion.go` — 13 conversion actions (JSON, XML, CSV, Excel, etc.)
- [x] `internal/executor/actions/collections.go` — 11 collection actions (List, Map operations)
- [x] `internal/executor/actions/datetime.go` — 9 date/time actions
- [x] `internal/executor/actions/parameter.go` — `ParameterAction`, `ParameterCollectionAction`
- [x] `internal/executor/actions/sequence.go` — `GetNextValueFromSequenceAction`
- [x] `internal/executor/actions/fromto.go` — all `FromTo*` actions
- [x] `internal/executor/actions/http_actions.go` — `WebServiceRestAction`, `WebServiceSoapAction`, `GetOAuthTokenAction`, `GetImageFromUrl`, `HeaderOasisSoapAction`
- [x] `internal/executor/actions/database.go` — 4 DB query actions via external connection cache
- [x] `internal/executor/actions/monitoring_misc.go` — `ShowErrorMessageInMonitoringAction`, `ShowObjectDetailsInMonitoringAction`, `ThreadSleepAction`, `TestConnectionAction`, `CreateRandomUUID`, `ReturnLogIdentifierAction`, `CustomStatusReturnAction`, `ValueValidationAction`
- [x] `internal/executor/actions/deps.go` — `Deps` struct with repo interfaces + crypto password + DBConnector
- [x] `internal/executor/actions/register.go` — `ActionRegistry`, thread-safe map keyed by Java class name
- [x] `WorkflowLogFlags` DB lookup via `GetLogFlags` on `ParameterRepo`
- [x] 74 action unit tests in `actions_test.go`

---

## Phase 9 — Java Bridge (gRPC) & Executor Management ✅

- [x] `proto/java_executor.proto` with `Execute`, `Health`, `ReportMetrics` RPCs + `TraceContext` field
- [x] Generated Go stubs (`internal/executor/pb/java_executor.pb.go`)
- [x] `internal/executor/java_bridge.go` — gRPC client, per-executor connection cache, round-robin, retry on transport error, mark unhealthy, metrics + trace context propagation
- [x] Parse all signal types from `ExecuteResponse.signal`
- [x] Handle gRPC transport errors as `ActionError`; mark executor `UNHEALTHY` on failure
- [x] Write `LogLine` from `ExecuteResponse.logs` as `monitoring_line` rows
- [x] On non-empty `ExecuteResponse.stacktrace`: write ERROR `monitoring_line` + `monitoring_line_details`
- [x] Java-only action routing through bridge
- [x] `POST /internal/executors/register` endpoint
- [x] Executor eviction background goroutine
- [x] `ReportMetrics` gRPC server-streaming handler (`grpc_server.go`)

---

## Phase 10 — REST Workflow Execution & Dispatcher ✅

- [x] `internal/queue/dispatcher.go` — `SELECT FOR UPDATE SKIP LOCKED` poll loop
- [x] Dispatcher goroutine startup in `main.go`
- [x] `/{clientPrefix}/{workflowName}` route for all HTTP methods
- [x] Inbound auth validation (Basic, Bearer from workflow config)
- [x] Build initial `ExecutionContext` from HTTP request
- [x] Enforce `timeout` (cap at 14400s)
- [x] Compose HTTP response from chain result
- [x] Record monitoring process (RUNNING → SUCCESS/ERROR/CANCELLED/TIMEOUT)
- [x] Enforce 5 MB DEBUG cap per execution
- [x] Dashboard `RecordStart` and `RecordEnd`
- [x] Failure counting and auto-deactivation logic (in dispatcher)
- [x] `urlreintegrate` call on failure
- [x] DB-queue async dispatch path

---

## Phase 11 — JOB Workflow Execution ✅

- [x] `internal/scheduler/scheduler.go` — ticks every 5s, `SELECT FOR UPDATE SKIP LOCKED`
- [x] Scheduler goroutine startup in `main.go`
- [x] JOB create/`applyToMain` → upsert in `job_schedule`
- [x] Workflow delete/deactivation → `job_schedule.active = FALSE`
- [x] Client eligibility check before scheduling
- [x] `pendingjobschedulingremoval` cleanup on scheduler tick

---

## Phase 12 — Compile Validation ✅

- [x] `executor/compile.go` — `Compile()` walks chain, validates nodes, produces `CompileMessage` list
- [x] Checks for missing `actionType` (CRITICAL), `quarantine` routing key (ALERT), disabled/cancelled flags (INFO)
- [x] `logLevel` field validation — emits ALERT for invalid values
- [x] `Compile()` called from `service/workflow.go` on every `Save()`; HTTP 400 returned on `CRITICAL`
- [x] `POST /compile` standalone compile validation endpoint

---

## Phase 13 — Export / Import ✅

- [x] Encrypted export/import for workflows, credentials, parameters
- [x] AES-256-GCM encryption via `internal/crypto`
- [x] Upsert semantics on import
- [x] `handler/exportimport.go` — 9 endpoints: export-item, export-all, import-all for each resource type
- [x] Routes: `POST /{client}/workflows/export-item/{workflowName}`, `export-all`, `import-all`; same pattern for credentials and parameters

---

## Phase 14 — Observability ✅

- [x] Structured `slog` logging throughout
- [x] `GET /health` endpoint (DB liveness + executor check)
- [x] `internal/metrics/metrics.go` — `Recorder` with 6 Prometheus collectors; no-op when disabled
- [x] `internal/tracing/tracing.go` — OTEL `Provider` with OTLP HTTP export; no-op when endpoint empty
- [x] `chain.go` — per-action OTEL spans + action duration/error metrics
- [x] `java_bridge.go` — bridge call metrics + `TraceContext` field 6 propagated in gRPC request
- [x] `handler/execution.go` — `SetObservability()`, root OTEL span per REST execution, workflow start/end metrics
- [x] `queue/dispatcher.go` — `SetObservability()`, root OTEL span per JOB execution, workflow start/end metrics
- [x] `cmd/server/main.go` — `metrics.New()` + `tracing.Init()` wired; `GET /metrics` registered (no auth); `tracingProvider.Shutdown()` on graceful shutdown
- [x] `proto/java_executor.proto` — `string trace_context = 6` added to `ExecuteRequest`

---

## Phase 15 — End-to-End Testing ✅

- [x] 18 integration tests passing: Health, WorkflowCRUD, DuplicateCreate, Compile, Historic, CredentialCRUD, ParameterCRUD, FromToCRUD, AICatalogCRUD, SequenceCRUD, MonitoringReadOnly, ExecutorRegistry, ClientEndpoints, CrudDatabaseCRUD, CrudDatabaseClassnames, WorkflowExportImport, CredentialExportImport, ParameterExportImport
- [x] `TestWorkflowRESTExecution` — creates a REST workflow with `FinalizeExecutionAction` (native Go), applies it, executes via `POST /{client}/{workflow}`, verifies 204 response and `monitoring_process` record with `result_status=SUCCESS`
- [x] `TestJOBSchedulingAndDispatch` — creates a JOB workflow, applies it (upserts `job_schedule`), force-sets `next_run_at` to the past, waits for the scheduler tick + dispatcher to run, verifies a `monitoring_process` record with `is_job=true` and `result_status=SUCCESS`
- [x] `TestFailureCountingAndDeactivation` — creates a REST workflow with `maxfailuresbeforedeactivation=2` and an unregistered action type (always fails via Java bridge), enqueues two executions via `QueueRepo.Enqueue`, waits for the dispatcher to process both, verifies `active='N'` and `consecutive_failure_count >= 2`, then confirms REST execution returns 503
