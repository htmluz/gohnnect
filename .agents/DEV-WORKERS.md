# Development Guide — Workers, Monitoring & Staging

Canonical rules for the execution queue, built-in scheduler, monitoring tables, dashboard, staging/versioning, and failure handling.

---

## Execution Queue (DB-backed, no AMQP)

There is no RabbitMQ or external message broker. Asynchronous execution dispatch uses a **PostgreSQL-backed queue** table.

### Queue Table

```sql
execution_queue (
  id               BIGSERIAL PRIMARY KEY,
  client_prefix    VARCHAR NOT NULL,
  workflow_name    VARCHAR NOT NULL,
  integration_type VARCHAR NOT NULL,   -- REST, JOB
  payload          JSONB NOT NULL,     -- serialized ExecutionContext seed
  pool_name        VARCHAR NOT NULL DEFAULT 'community',
  status           VARCHAR NOT NULL DEFAULT 'PENDING',  -- PENDING, RUNNING, DONE, FAILED
  attempts         INT NOT NULL DEFAULT 0,
  max_attempts     INT NOT NULL DEFAULT 1,
  scheduled_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  claimed_at       TIMESTAMPTZ,
  claimed_by       VARCHAR,    -- pod name / hostname
  completed_at     TIMESTAMPTZ,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
)
```

### Dispatcher Worker

`internal/queue/dispatcher.go` — runs as a goroutine at startup.

Poll loop (default interval: 1 second, configurable via `QUEUE_POLL_INTERVAL`):
1. `SELECT ... FOR UPDATE SKIP LOCKED` — claim a batch of `PENDING` rows where `scheduled_at <= now()`.
2. Mark claimed rows as `RUNNING`, set `claimed_at` and `claimed_by`.
3. For each claimed row: look up the workflow, build `ExecutionContext` from `payload`, run the action chain.
4. On completion: mark row `DONE`. On unrecoverable error: mark `FAILED` (or re-queue if `attempts < max_attempts`).

`SELECT FOR UPDATE SKIP LOCKED` ensures safe concurrent workers — no row is claimed twice across multiple Go instances.

### Routing Key / Pool Assignment

The old AMQP `routingkey` is replaced by the `pool_name` column on the queue row:
- `"community"` (default) → `pool_name = "community"`
- `"quarantine"` → triggers a compile-time `ALERT`; dispatched to `pool_name = "community"` unless overridden
- Any other value → treated as the `pool_name` directly

---

## Built-in Scheduler (replaces Quartz)

JOB workflows are scheduled entirely within the Go service. No external Quartz microservice.

### Schedule Table

```sql
job_schedule (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  client_prefix   VARCHAR NOT NULL,
  workflow_name   VARCHAR NOT NULL,
  cron_expression VARCHAR NOT NULL,
  pool_name       VARCHAR NOT NULL DEFAULT 'community',
  timeout         INT NOT NULL DEFAULT 14400,
  multithread     INT NOT NULL DEFAULT 1,
  active          BOOLEAN NOT NULL DEFAULT TRUE,
  next_run_at     TIMESTAMPTZ,
  last_run_at     TIMESTAMPTZ,
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (client_prefix, workflow_name)
)
```

### Scheduler Worker

`internal/scheduler/scheduler.go` — runs as a goroutine at startup.

On each tick (every 5 seconds):
1. `SELECT ... FOR UPDATE SKIP LOCKED` all `job_schedule` rows where `active = TRUE` and `next_run_at <= now()`.
2. For each due row: insert a row into `execution_queue` with `scheduled_at = now()` and `integration_type = 'JOB'`.
3. Compute the next `next_run_at` from the cron expression and update the row.

**Cron parsing:** use `github.com/robfig/cron/v3`. The scheduler only enqueues — the dispatcher handles execution.

### Client Eligibility

Before enqueuing a JOB, verify:
- `client.active = 'S'`
- `client.platform = 'S'`
- `client.cutdate` is in the past

If not eligible, skip and log a warning. Do not remove the schedule.

### Schedule Lifecycle

- On workflow `create` or `applyToMain()` with `integrationType = JOB`: upsert a row in `job_schedule`.
- On workflow `delete` or deactivation (`active = 'N'`): set `job_schedule.active = FALSE`.
- `SCHEDULE_APPLY_NOW=true`: every staging save also calls `applyToMain()` and upserts the schedule immediately.
- `pendingjobschedulingremoval` flag: when set, the scheduler worker sets `job_schedule.active = FALSE` on its next tick and clears the flag.

---

## Monitoring (Built-in)

All execution records are stored directly in the application's own PostgreSQL database, in the tenant schema. Monitoring is not an external microservice.

### Tables

```sql
-- One record per workflow execution
monitoring_process (
  monitoring_process_id  VARCHAR PRIMARY KEY,  -- "{TYPE}_{yyyy-MM-dd_HH-mm-ss}.{nanos}"
  process_type           VARCHAR NOT NULL,      -- e.g. "workflowrest", "workflow"
  integration_identifier VARCHAR NOT NULL,      -- workflow name
  result_status          VARCHAR NOT NULL,      -- RUNNING/FATAL/SUCCESS/ERROR/CANCELLED/TIMEOUT
  start_date_time        TIMESTAMPTZ NOT NULL,
  end_date_time          TIMESTAMPTZ,
  is_job                 BOOLEAN DEFAULT FALSE,
  client_prefix          VARCHAR NOT NULL,
  total_bytes            BIGINT DEFAULT 0
)

-- One record per log line within an execution
monitoring_line (
  id                     BIGSERIAL PRIMARY KEY,
  monitoring_process_id  VARCHAR NOT NULL REFERENCES monitoring_process(monitoring_process_id),
  timestamp              TIMESTAMPTZ NOT NULL,
  level                  VARCHAR NOT NULL,      -- DEBUG/INFO/WARN/ERROR/FATAL
  message                TEXT,                  -- truncated to 8000 bytes
  has_details            BOOLEAN DEFAULT FALSE,
  id_to_reintegrate      VARCHAR,
  client_prefix          VARCHAR NOT NULL,
  action_name            VARCHAR,
  action_type            VARCHAR
)

-- Optional large details blob
monitoring_line_details (
  line_id  BIGINT PRIMARY KEY REFERENCES monitoring_line(id),
  details  JSONB NOT NULL
)
```

### Verbosity Control

Log verbosity is resolved through a two-level hierarchy. The action level always wins.

#### Workflow-level baseline (keyValue entries in `parameters` table)

Looked up at execution start and cached for the duration of the run:

- `ignoreLog.{processType}.{integrationIdentifier}` = `"S"` → suppress ALL non-ERROR logs (effective level: ERROR)
- `ignoreInfo.{processType}.{integrationIdentifier}` = `"S"` → suppress INFO (effective level: WARN)
- `ignoreDebug.{processType}.{integrationIdentifier}` = `"S"` → suppress DEBUG (effective level: INFO)

When none of these flags are set, the effective workflow level is DEBUG (all logs pass).

#### Action-level override

Each action node in `starterAction` JSON may include an optional `logLevel` field:

```json
{
  "actionType": "com.example.SomeAction",
  "actionName": "myAction",
  "logLevel": "DEBUG"
}
```

Valid values: `"DEBUG"`, `"INFO"`, `"WARN"`, `"ERROR"`, `"INHERIT"` (or absent = `INHERIT`).

#### Resolution algorithm

```
effectiveLevel(action) =
  if action.logLevel != INHERIT → action.logLevel
  else                          → workflowEffectiveLevel(keyValueFlags)
```

A log line is written only if `line.level >= effectiveLevel(action)`.

#### Log line size limits

- `monitoring_line.message`: truncated to **8,000 bytes**. Append `...[truncated]` if truncated.
- Total debug bytes per execution: 5 MB cap tracked in `monitoring_process.total_bytes`. Once reached, DEBUG lines are dropped and a single WARN is written: `"Debug log limit (5MB) reached — further DEBUG lines suppressed"`.

### Internal Interface (same process, no HTTP)

```go
type Monitor interface {
    CreateProcess(ctx context.Context, p *MonitoringProcess) error
    FinishProcess(ctx context.Context, id string, status MonitoringStatus, endTime time.Time) error
    AddLine(ctx context.Context, line *MonitoringLine) error
    AddDetails(ctx context.Context, lineID int64, details map[string]any) error
    GetProcess(ctx context.Context, clientPrefix, id string) (*MonitoringProcess, error)
}
```

The executor calls this interface directly. No HTTP round-trips.

### Query/Cockpit HTTP Endpoints

UI query endpoints are exposed under `/{clientPrefix}/monitoring/*` and `/{clientPrefix}/monitoringprocess/*` and served by `handler/monitoring.go`.

| Method | Path | Description |
|--------|------|-------------|
| GET | `/{clientPrefix}/monitoring` | List all monitoring processes (paginated) |
| GET | `/{clientPrefix}/monitoring/by-workflow/{workflow}` | List monitoring processes for a specific workflow |
| GET | `/{clientPrefix}/monitoring/{id}` | Get a specific monitoring process with its lines |

Query params for list endpoints: `limit` (default 50), `offset` (default 0)

### Executor Management Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/common/executor/native-actions` | List native Go action type strings |
| GET | `/common/executor/all-actions` | List all actions (Go + Java) with metadata |
| GET | `/common/executor/pools` | List all executor pools |
| GET | `/common/executor/pool/{clientPrefix}` | Get pool assigned to a tenant |
| PUT | `/common/executor/pool/{clientPrefix}` | Assign a tenant to a pool |
| GET | `/common/executor/registry` | List registered executors |
| POST | `/common/executor/register` | Register an executor |
| GET | `/common/executor/native-actions` | List available native Go actions |

Query param for `/common/executor/all-actions`: `clientPrefix` (default "public")

Response format for `/common/executor/all-actions`:
```json
[
  {
    "actionType": "br.com.senior.plutaoapp.workflow.actions.CreateStringValueAction",
    "category": "string",
    "description": "Creates a string value and stores it in context",
    "inputSchema": "{}",
    "isNative": false
  },
  {
    "actionType": "br.com.senior.plutaoapp.workflow.actions.CreateEmptyListAction",
    "category": "collection", 
    "description": "Creates an empty list in context",
    "inputSchema": "{}",
    "isNative": true
  }
]
```

---

## Dashboard (Built-in)

The external dashboard microservice is replaced by built-in counters in the same Postgres DB.

### Table

```sql
dashboard_execution (
  client_prefix         VARCHAR NOT NULL,
  workflow_name         VARCHAR NOT NULL,
  process_type          VARCHAR NOT NULL,
  last_execution_start  TIMESTAMPTZ,
  last_execution_end    TIMESTAMPTZ,
  last_execution_status VARCHAR,
  running_count         INT DEFAULT 0,
  PRIMARY KEY (client_prefix, workflow_name, process_type)
)
```

### Interface

```go
type Dashboard interface {
    RecordStart(ctx context.Context, clientPrefix, workflowName, processType string, t time.Time) error
    RecordEnd(ctx context.Context, clientPrefix, workflowName, processType string, status MonitoringStatus, t time.Time) error
}
```

Called at start and end of every execution. Uses `INSERT ... ON CONFLICT DO UPDATE` (upsert).

---

## Staging & Versioning

### Tables
- `workflow_staging` — draft (all definition columns, no operational columns)
- `workflow` — live/main (all columns including operational)
- `workflow_historic` — history (staging columns + `id bigserial PK`)

### Staging Definition Columns
`workflowName`, `workflowDescription`, `integrationType`, `starterAction`, `urlReintegrate`, `active`, `clientPrefix`, `routingkey`, `timeout`, `multithread`, `lastModifiedBy`, `createdAt`, `lastModified`

### Operational Columns (main table only)
`maxfailuresbeforedeactivation`, `emailstonotifyafterfailure`, `pendingnotificationaboutdeactivation`, `pendingjobschedulingremoval`, `consecutivefailurecount`

### Create Flow
On first create: write to BOTH `workflow_staging` AND `workflow` simultaneously.

### Save Flow
All `save()` operations write ONLY to `workflow_staging`.

### Apply (promote) Flow
1. Hash staging (MD5). Exclude from hash: `lastModified`, `createdAt`, `lastModifiedBy`, `deploy_description` keyValue.
2. Hash current main. Same exclusions.
3. If identical → no-op.
4. Write current main to `workflow_historic` (generates new `id`).
5. Copy staging definition columns to `workflow` main record.
6. If JOB: upsert the schedule in `job_schedule`.

### Rollback Flow
`POST /{clientPrefix}/workflows/historic/rollback/{id}`:
1. Load `workflow_historic` record by numeric `id`.
2. Write its definition columns back to `workflow_staging`.

### `SCHEDULE_APPLY_NOW` Mode
If env `SCHEDULE_APPLY_NOW=true`: every save also calls `applyToMain()` and upserts the schedule.

### VersionStore Abstraction

```go
// Phase 1: DBVersionStore — writes to workflow_historic.
// Future: GitVersionStore — commits JSON to a Git repository.
type VersionStore interface {
    SaveVersion(ctx context.Context, clientPrefix, workflowName string, definition WorkflowDefinition, meta VersionMeta) (string, error)
    ListVersions(ctx context.Context, clientPrefix, workflowName string) ([]VersionSummary, error)
    GetVersion(ctx context.Context, clientPrefix, workflowName, versionID string) (*WorkflowDefinition, error)
}

type VersionMeta struct {
    ModifiedBy  string
    Description string
    ModifiedAt  time.Time
}

type VersionSummary struct {
    ID          string
    ModifiedBy  string
    Description string
    ModifiedAt  time.Time
}
```

`DBVersionStore` writes to `workflow_historic`. `applyToMain()` calls `VersionStore.SaveVersion` before overwriting the main record. `rollback` reads via `VersionStore.GetVersion`. The active implementation is injected in `main.go`.

---

## Failure Handling

On each workflow execution failure:
1. Increment `consecutivefailurecount`.
2. If `maxfailuresbeforedeactivation > 0` and count reaches threshold:
   - Set `active = 'N'`.
   - Set `pendingnotificationaboutdeactivation = true`.
   - For JOB: set `pendingjobschedulingremoval = true`.
   - Send alert email to `emailstonotifyafterfailure`.
3. On success: reset `consecutivefailurecount = 0`.
4. If `urlreintegrate` is set on failure: make a POST call to that URL.

---

## Execution Kill API

`PUT /kill/{clientPrefix}/{executionId}`:
- Cancel the in-flight execution identified by `executionId` (monitoring process ID).
- Set `action.canceled = true` on the running action chain.
- Respond with HTTP 499 and `CancelledSignal`.

---

## Health Check

`GET /health`:
- Execute `SELECT 1` against the DB.
- Call `JavaExecutor.Health` via gRPC on at least one executor per pool.
- Return HTTP 200 `{"status":"ok"}` if both pass.
- Return HTTP 503 `{"status":"error","detail":"..."}` if either fails.
