# Gohnnect Java Executor — Implementation Spec

## What this is

A standalone Java 21 gRPC server that executes workflow actions on behalf of
the Go platform. The Go platform dispatches individual action nodes to it via
gRPC; the executor runs them using BeanShell and returns the result.

The executor does **not** own chain traversal, token substitution, context
management, or routing — Go handles all of that. The executor only needs to:

1. Register itself with the Go platform on startup
2. Stream health metrics to the Go platform every 30 s
3. Serve the `Execute` RPC and run action scripts via BeanShell
4. Serve the `Health` RPC

---

## Proto contract

File: `proto/java_executor.proto` (already exists in the Go repo at
`app/proto/java_executor.proto`). Generate Java stubs from it.

```protobuf
syntax = "proto3";
package executor;
option java_package = "com.gohnnect.executor.proto";

service JavaExecutor {
  rpc Execute(ExecuteRequest)            returns (ExecuteResponse);
  rpc Health(HealthRequest)             returns (HealthResponse);
  rpc ReportMetrics(stream MetricsPush) returns (MetricsAck);
}

message ExecuteRequest {
  string action_type   = 1;  // fully-qualified class name
  string action_config = 2;  // full ActionNode JSON (tokens already resolved)
  string context       = 3;  // JSON Map<String,Object> execution context
  string client_prefix = 4;  // tenant identifier (for logging)
  string log_level     = 5;  // DEBUG | INFO | WARN | ERROR
  string trace_context = 6;  // W3C traceparent header
}

message ExecuteResponse {
  string output     = 1;  // JSON-serialized output value (on success)
  string signal     = 2;  // flow-control signal string (see Signal Grammar)
  string error      = 3;  // short error summary (non-empty = error)
  string stacktrace = 4;  // full Java stack trace
  repeated LogLine logs = 5;
}

message LogLine {
  string level        = 1;  // DEBUG | INFO | WARN | ERROR
  string message      = 2;
  int64  timestamp_ms = 3;
}

message MetricsPush {
  string executor_address  = 1;  // "host:port" — identity key
  string pool_name         = 2;
  string status            = 3;  // HEALTHY | DEGRADED | UNHEALTHY
  double cpu_percent       = 4;
  int64  memory_used_bytes = 5;
  int64  memory_limit_bytes= 6;
  int64  jvm_heap_used     = 7;
  int64  jvm_heap_max      = 8;
  int32  thread_count      = 9;
  int64  timestamp_ms      = 10;
}

message MetricsAck  { bool accepted = 1; }
message HealthRequest  {}
message HealthResponse { bool ready = 1; string message = 2; }
```

---

## Configuration (env vars)

| Var | Default | Description |
|-----|---------|-------------|
| `EXECUTOR_GRPC_PORT` | `9090` | Port this executor listens on |
| `EXECUTOR_POOL_NAME` | `community` | Pool this executor belongs to |
| `PLATFORM_GRPC_HOST` | `localhost` | Go platform gRPC host |
| `PLATFORM_GRPC_PORT` | `9091` | Go platform gRPC port |
| `EXECUTOR_ADDRESS`   | (required) | `host:port` the Go platform uses to dial back, e.g. `executor-pod-1:9090` |
| `LOG_LEVEL`          | `INFO` | Default log level |

---

## Startup sequence

```
1. Start gRPC server on EXECUTOR_GRPC_PORT
2. Dial Go platform at PLATFORM_GRPC_HOST:PLATFORM_GRPC_PORT (insecure)
3. Open client-streaming ReportMetrics RPC to Go platform
4. Send first MetricsPush immediately (status=HEALTHY)
5. Schedule MetricsPush every 30 s on a background thread
6. Serve Execute and Health RPCs
```

There is no separate HTTP registration call. The Go platform's `GRPCServer`
calls `RegisterExecutor` (upsert) when it receives the first `MetricsPush`.

On clean shutdown:
- Stop the metrics push loop
- Close the streaming RPC (Go replies with `MetricsAck{accepted:true}`)
- Shutdown gRPC server with a 5 s grace period

---

## Execute RPC — implementation

This is the core of the executor. Go calls this for every action node it
cannot handle natively.

### Input
- `action_type` — what to run, e.g.
  `br.com.senior.plutaoapp.workflow.actions.WebServiceRestAction`
- `action_config` — full ActionNode JSON (all `#token#` already replaced by Go)
- `context` — JSON `Map<String,Object>` execution context
- `log_level` — effective log level for this action

### What to do

```
1. Parse action_config as JsonObject (Jackson / Gson)
2. Parse context as Map<String, Object>
3. Collect LogLine records during execution (replace java.util.logging)
4. Dispatch to BeanShell interpreter:
   a. Bind "actionConfig" = parsed JsonObject
   b. Bind "context"      = parsed Map<String, Object>
   c. Bind "logger"       = LogCollector (captures level + message)
   d. Load the BeanShell script for action_type (see Script Loading below)
   e. interpreter.eval(script)
   f. Object output = interpreter.get("output")
   g. String signal = (String) interpreter.get("signal")   // may be null
5. Build ExecuteResponse:
   - output    = toJson(output)  (empty string if null)
   - signal    = signal != null ? signal : ""
   - logs      = collected LogLines
6. On any exception:
   - error     = e.getMessage()
   - stacktrace = stackTraceToString(e)
   - logs      = whatever was collected before the throw
```

### Signal grammar (ExecuteResponse.signal)

The `signal` field is read by Go after every action. If the BeanShell script
needs to emit a flow signal, it sets the `signal` variable before returning.

| Value | Effect on Go side |
|-------|-------------------|
| `""` or unset | Normal completion; Go reads `output` |
| `RETURN:<json>` | End chain, return value (e.g. `RETURN:"hello"`) |
| `GOTO:<actionName>` | Jump to named action |
| `CONTINUE` | Loop continue |
| `BREAK` | Loop break |
| `VALIDATION_ERROR:<httpStatus>:<message>` | Abort with HTTP status |
| `CANCELED` | Execution was cancelled |
| `ERROR:<message>` | Generic error |

Scripts set it like: `signal = "RETURN:" + toJson(someValue);`

---

## Script loading

The executor resolves which BeanShell script to run by mapping `action_type`
to a `.bsh` file:

```
action_type = "br.com.senior.plutaoapp.workflow.actions.WebServiceRestAction"
              → scripts/WebServiceRestAction.bsh
```

Strip the prefix `br.com.senior.plutaoapp.workflow.actions.`, use the
remaining class name as the script filename.

Scripts live in `src/main/resources/scripts/`. They are loaded as classpath
resources and cached in memory after first load.

If no script is found for an `action_type`, return:
```
ExecuteResponse {
  error = "no script found for action type: " + action_type
}
```

---

## BeanShell script contract

Each script receives these bound variables:

| Variable | Type | Description |
|----------|------|-------------|
| `actionConfig` | `Map<String, Object>` | Parsed ActionNode JSON |
| `context` | `Map<String, Object>` | Execution context (mutable) |
| `logger` | `ScriptLogger` | `logger.info("msg")`, `.warn()`, `.error()`, `.debug()` |

Each script must set at least one of:

| Variable | Type | Description |
|----------|------|-------------|
| `output` | `Object` | Return value (JSON-serialized, stored in context by Go) |
| `signal` | `String` | Flow-control signal string |

Scripts can mutate `context` directly. Go sees the updated context **only via
the normal output/signal mechanism** — it does not read context back from the
executor. Scripts should set `output` to whatever value should be stored in
`context[actionName]` on the Go side.

### Example: FinalizeExecutionAction.bsh
```bsh
String objectName = (String) actionConfig.get("objectName");
Object value = context.get(objectName);
output = value;
signal = "RETURN:" + toJson(value);
```

### Example: WebServiceRestAction.bsh
```bsh
String url    = (String) actionConfig.get("wsUrl");
String method = (String) actionConfig.get("wsMethod");
String body   = (String) actionConfig.get("content");
// ... build HTTP request, execute, set output = responseBody
output = responseBody;
```

---

## Thread model

Use a fixed thread pool sized to `Runtime.getRuntime().availableProcessors() * 2`.
Each `Execute` RPC is handled by one thread. BeanShell interpreters are **not**
thread-safe — create a new `Interpreter` per request (cheap, stateless scripts).

---

## Project structure

```
executor/
├── build.gradle (or pom.xml)
├── proto/
│   └── java_executor.proto          ← copy from Go repo
├── src/main/java/com/gohnnect/executor/
│   ├── Main.java                    ← startup, env config, gRPC server
│   ├── grpc/
│   │   ├── ExecutorServiceImpl.java ← implements JavaExecutorGrpc.JavaExecutorImplBase
│   │   └── MetricsReporter.java    ← background thread, client-streaming RPC
│   ├── engine/
│   │   ├── ScriptEngine.java        ← BeanShell dispatch + script cache
│   │   └── ScriptLogger.java        ← LogLine collector bound into scripts
│   └── util/
│       └── JsonUtil.java            ← thin Jackson wrapper (toJson / fromJson)
└── src/main/resources/
    └── scripts/
        ├── FinalizeExecutionAction.bsh
        ├── ReturnValueAction.bsh
        ├── GoToAction.bsh
        ├── WebServiceRestAction.bsh
        └── ... (one file per action type)
```

---

## Dependencies (Gradle)

```groovy
dependencies {
    implementation 'io.grpc:grpc-netty-shaded:1.63.0'
    implementation 'io.grpc:grpc-protobuf:1.63.0'
    implementation 'io.grpc:grpc-stub:1.63.0'
    implementation 'com.fasterxml.jackson.core:jackson-databind:2.17.0'
    implementation 'org.beanshell:bsh:2.1.1'
    compileOnly     'javax.annotation:javax.annotation-api:1.3.2'
}
```

Use `protobuf-gradle-plugin` to generate gRPC stubs from the proto file.

---

## Actions to implement (BeanShell scripts)

These are the action types Go **cannot** handle natively (not in its
`ActionRegistry`) and will therefore dispatch to this executor. Implement
them as `.bsh` scripts in priority order:

### Priority 1 — HTTP / integration
| Script | Key config fields | What it does |
|--------|------------------|--------------|
| `WebServiceRestAction` | `wsUrl`, `wsMethod`, `content`, `wsAuthenticationType`, `wsAuthenticationToken`, `credentialName`, `customHeader`, `ignoreException`, `connectAndReadTimeout`, `sslValidation` | HTTP request, returns response body |
| `WebServiceSoapAction` | same + SOAP envelope fields | SOAP/HTTP request |
| `GetOAuthTokenAction` | `credentialName` | Fetches OAuth2 token, returns token string |

### Priority 2 — Data / format
| Script | Key config fields | What it does |
|--------|------------------|--------------|
| `ConvertJsonStringToJsonObjectAction` | `objectName` | ctx[objectName] string → parsed object |
| `ConvertObjectToJsonStringAction` | `objectName` | ctx[objectName] → JSON string |
| `ConvertXmlToJsonStringAction` | `objectName` | XML string → JSON string |
| `ConvertXmlStringToObjectAction` | `objectName` | XML string → parsed map |
| `ConvertObjectToXmlStringAction` | `objectName` | object → XML string |
| `CSVToObjectListAction` | `objectName`, `delimiter`, `hasHeader` | CSV string → list of maps |
| `CSVFromObjectListAction` | `objectName`, `delimiter` | list of maps → CSV string |

### Priority 3 — String ops
| Script | Key config fields | What it does |
|--------|------------------|--------------|
| `StringReplaceAction` | `sourceString`, `searchString`, `replaceString` | string replace |
| `CreateStringValueAction` | `stringValue` | returns literal string value |
| `SubstringAction` | `sourceString`, `begin`, `end` | substring |
| `IndexOfAction` | `sourceString`, `searchString` | returns index |
| `RpadAction` / `LpadAction` | `sourceString`, `padChar`, `length` | pad string |
| `RegexReplaceAction` | `sourceString`, `regex`, `replaceString` | regex replace |
| `SplitStringByDelimiterAction` | `sourceString`, `delimiter` | split → list |
| `JoinArrayIntoStringAction` | `objectName`, `delimiter` | list → joined string |
| `ConcatStringFromListStringAction` | `objectName` | concat list of strings |

### Priority 4 — Collections
| Script | Key config fields | What it does |
|--------|------------------|--------------|
| `ListStringAction` | `listValues` | returns list of strings |
| `CreateEmptyListAction` | — | returns `[]` |
| `CreateEmptyMapAction` | — | returns `{}` |
| `AddObjectToListAction` | `objectName`, `targetList` | appends object to list |
| `RemoveObjectFromListAction` | `objectName`, `targetList`, `index` | removes from list |
| `AddObjectToMapAction` | `objectName`, `targetMap`, `mapKey` | puts into map |
| `RemoveStringFromMapAction` | `targetMap`, `mapKey` | removes from map |
| `ReturnObjectByIndexFromListAction` | `objectName`, `index` | list[index] |

### Priority 5 — DateTime
| Script | Key config fields | What it does |
|--------|------------------|--------------|
| `DateNowAction` | `dateFormat` | current date string |
| `LocalDateNowAction` | `dateFormat` | current local date string |
| `DateNowTimestampAction` | — | current epoch ms as long |
| `ConvertDateToStringAction` | `objectName`, `dateFormat` | Date → string |
| `ConvertStringToLocalDate` | `objectName`, `dateFormat` | string → LocalDate |
| `SumDayInDateAction` | `objectName`, `days` | add N days to date |
| `DaysBetweenDatesActions` | `startDate`, `endDate` | days between two dates |

### Priority 6 — Misc
| Script | Key config fields | What it does |
|--------|------------------|--------------|
| `ShowErrorMessageInMonitoringAction` | `message` | sets signal = `ERROR:<message>` |
| `ShowObjectDetailsInMonitoringAction` | `objectName` | logs ctx[objectName] as INFO |
| `ThreadSleepAction` | `sleepTime` | Thread.sleep(sleepTime ms) |
| `CreateRandomUUID` | — | returns `UUID.randomUUID().toString()` |
| `ValueValidationAction` | `validationExpression`, `httpStatus`, `message` | evaluates expression; if false sets signal = `VALIDATION_ERROR:<status>:<message>` |
| `CustomStatusReturnAction` | `httpStatus`, `objectName` | sets signal = `VALIDATION_ERROR:<status>:` + toJson(ctx[objectName]) |

---

## Notes

- **Go already handles** all flow-control signals (`FinalizeExecutionAction`,
  `GoToAction`, `ForAction`, `ForMapAction`, etc.), string ops, collections,
  datetime, data conversion, and parameter/sequence/fromto actions natively.
  Do not duplicate those. Only implement the scripts for action types Go
  dispatches outward (i.e. anything **not** in Go's `ActionRegistry`).
- The `action_config` JSON that arrives has **all `#token#` placeholders
  already resolved** by Go. Scripts never need to do token substitution.
- Scripts must not do DB access or credential lookups — those are handled
  by Go-native actions. HTTP actions receive resolved credential tokens in
  their config (e.g. `wsAuthenticationToken` is already the real token value).
- BeanShell `Interpreter` is not thread-safe. Instantiate one per request.
- Keep scripts as thin as possible — just field extraction + Java stdlib call +
  set `output`. No framework, no IoC, no reflection.
