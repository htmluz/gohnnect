# Development Guide — Executor

Canonical rules for the action chain executor, Java bridge (gRPC), executor pool management, and the proto contract.

---

## Action Chain Executor

The executor lives in `internal/executor/`. It is the core of the runtime.

### Context Map

```go
type ExecutionContext map[string]any
```

Keys injected at start for REST workflows:
- `body` — raw request body string (`""` for GET)
- `params` — `map[string][]string` from query parameters
- `headers` — `map[string]string` all request headers
- `method` — HTTP method string
- `client` — clientPrefix string
- `nomeMetodo` — workflow name
- `workflow` — `*Workflow` struct
- `lastReturn` — updated after each action with its output
- `error_stacktrace` — `map[string]any` with `error`, `message`, `stacktrace` keys on parse failure

Additional keys for JOB:
- `urlReintegrate` — workflow's `urlreintegrate` field value

Internal keys (never logged/serialized):
- `mlog`, `applicationContext`, `objectMapper`, `firstAction`

### Flow Control Signals

Define as typed errors:
```go
type ReturnSignal struct { Value any }
type GoToSignal struct { Target string; LastReturn any }
type ContinueSignal struct{}
type BreakSignal struct{}
type ValidationErrorSignal struct { Status int; Message string; APIFormat bool }
type CancelledSignal struct{}
type ActionError struct {
    ActionName   string
    WorkflowName string
    LogID        string
    ClientPrefix string
    Cause        error
}
```

### Token Substitution

Before executing each action, resolve `#token#` and `#token.subkey#` placeholders in all string fields of the action config against the context map.

```go
func ResolveTokens(template string, ctx ExecutionContext) string {
    // Replace #key# with ctx[key]
    // Replace #key.subkey# with ctx[key].(map)[subkey]
}
```

### Native Go Actions vs Java Actions

Actions that CAN be reimplemented natively in Go (avoid executor round-trip):
- All string operations
- All data/type conversion actions
- All collection operations
- All date/time operations
- `WebServiceRestAction`, `WebServiceSoapAction`
- `ParameterAction`, `ParameterCollectionAction`
- `FromTo*` actions
- Database actions
- Monitoring actions

Actions that REQUIRE Java:
- `ExecuteJavaAction` (BeanShell interpreter — cannot be reimplemented)
- `IfAction` (SpEL condition)
- `ConditionalErrorAction` (SpEL condition)
- `SetValueExpressionAction` (SpEL expression)
- `SetValueConditionAction` (SpEL condition)
- `SetStringConditionAction` (SpEL condition)

---

## Java Bridge (gRPC — Multi-Pod Executors)

Java executor instances run as **separate Pods** in Kubernetes — not sidecars in the same Pod. Multiple executor Pods can be registered. Tenants can share general-purpose pools or have dedicated pools — this is the same concept as the old AMQP `routingkey`, now expressed as a `pool_name`.

### Executor Discovery

Executor Pods are **stateless and ephemeral** — they can churn (restart, scale up/down) at any time. Discovery uses a **hybrid model**:

**Step 1 — Pool DNS (Kubernetes headless Service):**

Each logical pool is backed by a Kubernetes headless Service. A headless Service returns all pod IPs from DNS resolution. The DNS name for a pool is stored in the `executor_pool` table:

```
Pool "community"  → executor-community.gohnnect.svc.cluster.local
Pool "acme"       → executor-acme.gohnnect.svc.cluster.local
```

**Step 2 — Pod self-registration:**

When an executor Pod starts up, it calls:
```
POST /internal/executors/register
```
with its own pod IP + gRPC port and the pool it belongs to. The Go app records it in `executor_registry`.

**Step 3 — Eviction:**

If a pod fails the health check (no metrics push for > 60s), the Go app marks it `UNHEALTHY`. Dead rows are garbage-collected on the next registration sweep.

### Executor Registry Tables

```sql
-- One row per logical pool.
executor_pool (
  pool_name     VARCHAR PRIMARY KEY,
  pool_dns_name VARCHAR NOT NULL,    -- e.g. "executor-community.gohnnect.svc.cluster.local"
  description   VARCHAR,
  created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
)

-- One row per live executor pod.
executor_registry (
  id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  address       VARCHAR NOT NULL UNIQUE,  -- gRPC host:port of this executor pod
  pool_name     VARCHAR NOT NULL REFERENCES executor_pool(pool_name),
  status        VARCHAR NOT NULL DEFAULT 'HEALTHY',  -- HEALTHY / DEGRADED / UNHEALTHY
  last_seen     TIMESTAMPTZ,
  registered_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  -- Latest metrics snapshot
  cpu_percent        DOUBLE PRECISION,
  memory_used_bytes  BIGINT,
  memory_limit_bytes BIGINT,
  jvm_heap_used      BIGINT,
  jvm_heap_max       BIGINT,
  thread_count       INT,
  metrics_updated_at TIMESTAMPTZ
)

-- Tenant → pool assignment. Default pool: "community".
executor_tenant_pool (
  client_prefix VARCHAR PRIMARY KEY,
  pool_name     VARCHAR NOT NULL REFERENCES executor_pool(pool_name)
)
```

### Routing Logic

1. Look up `client_prefix` → `pool_name` from `executor_tenant_pool` (default: `"community"`).
2. Select a `HEALTHY` executor from `executor_registry` where `pool_name` matches (round-robin or random).
3. Send the gRPC `Execute` call to that executor's `address`.
4. If the call fails, mark that executor `UNHEALTHY` and retry on the next available executor. If none are available, fail with `ActionError`.

### gRPC Connection Pool

The Go service maintains one `*grpc.ClientConn` per registered executor address. Connections are established lazily on first use and cached. When an executor deregisters or is evicted, its connection is closed. Use `grpc.WithTransportCredentials(insecure.NewCredentials())` — mTLS is handled at the service mesh level.

### Proto Contract

**File:** `proto/java_executor.proto`

```protobuf
syntax = "proto3";
package executor;

service JavaExecutor {
  rpc Execute(ExecuteRequest) returns (ExecuteResponse);
  rpc Health(HealthRequest) returns (HealthResponse);
  // Executor pods push metrics every 30 seconds via this stream.
  rpc ReportMetrics(stream MetricsPush) returns (MetricsAck);
}

message ExecuteRequest {
  string action_type    = 1; // fully-qualified Java class name
  string action_config  = 2; // JSON-serialized action fields
  string context        = 3; // JSON-serialized ExecutionContext
  string client_prefix  = 4;
  string log_level      = 5; // resolved effective log level (DEBUG/INFO/WARN/ERROR)
}

message ExecuteResponse {
  string output      = 1; // JSON-serialized action output value
  string signal      = 2; // signal spec below
  string error       = 3; // non-empty if the executor itself errored
  string stacktrace  = 4; // full Java stacktrace string
  repeated LogLine logs = 5;
}

message LogLine {
  string level        = 1; // DEBUG/INFO/WARN/ERROR
  string message      = 2;
  int64  timestamp_ms = 3;
}

message HealthRequest {}
message HealthResponse {
  bool   ready   = 1;
  string message = 2;
}

message MetricsPush {
  string executor_address    = 1;
  string pool_name           = 2;
  string status              = 3;  // "HEALTHY" | "DEGRADED" | "UNHEALTHY"
  double cpu_percent         = 4;
  int64  memory_used_bytes   = 5;
  int64  memory_limit_bytes  = 6;
  int64  jvm_heap_used       = 7;
  int64  jvm_heap_max        = 8;
  int32  thread_count        = 9;
  int64  timestamp_ms        = 10;
}

message MetricsAck {
  bool accepted = 1;
}
```

**Signal values in `ExecuteResponse.signal`:**
- `""` — normal completion, output is in `output`
- `RETURN:<json-value>` — `ReturnActionException`
- `GOTO:<actionName>` — `GoToActionException`
- `CONTINUE` — `ContinueActionException`
- `BREAK` — `BreakActionException`
- `VALIDATION_ERROR:<status>:<message>` — `ValidationErrorException`
- `CANCELED` — `CanceledProcessException`
- `ERROR:<message>` — `ActionProcessingException`

### Metrics Push (Executor → Go App)

Executor pods push metrics every **30 seconds** via `ReportMetrics`. The Go app:

1. Updates `executor_registry` with the latest metrics snapshot and sets `last_seen = now()`.
2. Derives `status` from the payload's `status` field.
3. Any executor not seen for > 60 seconds is automatically marked `UNHEALTHY`.

### Timeout

On every `Execute` call the Go service sets a gRPC deadline equal to the remaining workflow timeout. If the deadline is exceeded, the context is cancelled and the execution is finalised as `TIMEOUT`.

### Executor Sandboxing (Action Isolation)

**Every action invocation inside the Java executor MUST be wrapped in a `try/catch(Throwable)` block.**

```java
try {
    Object result = action.execute(context);
    return buildSuccessResponse(result);
} catch (KnownSignalException e) {
    return buildSignalResponse(e);
} catch (Throwable t) {
    String stacktrace = ExceptionUtils.getStackTrace(t);
    logger.error("Action {} threw: {}", actionType, t.getMessage(), t);
    return ExecuteResponse.newBuilder()
        .setError(t.getClass().getName() + ": " + t.getMessage())
        .setStacktrace(stacktrace)
        .build();
}
```

**The executor pod MUST NOT crash** due to any action failure.

The Go app, on receiving a non-empty `stacktrace` in `ExecuteResponse`:
1. Creates a `monitoring_line` at ERROR level with the short `error` as the message.
2. Creates a `monitoring_line_details` row with a JSONB blob:
   ```json
   {
     "type": "java_stacktrace",
     "exception_class": "java.lang.OutOfMemoryError",
     "message": "Java heap space",
     "stacktrace": "java.lang.OutOfMemoryError: Java heap space\n\tat ..."
   }
   ```
3. Sets `monitoring_line.has_details = true`.

---

## Compile Validation

Every `save()` triggers a walk of the action chain calling `compile()` on each node.

```go
type CompileSeverity string
const (
    CompileSeverityInfo     CompileSeverity = "INFO"
    CompileSeverityAlert    CompileSeverity = "ALERT"
    CompileSeverityError    CompileSeverity = "ERROR"
    CompileSeverityCritical CompileSeverity = "CRITICAL"
)

type CompileMessage struct {
    Severity   CompileSeverity `json:"severity"`
    ActionName string          `json:"actionName"`
    Message    string          `json:"message"`
}
```

A `CRITICAL` severity blocks the save — return HTTP 400 with the messages list.

Standalone endpoint: `POST /workflows/compile` — validate without saving.
