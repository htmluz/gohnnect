# Known Bugs & Gaps

This file tracks confirmed bugs, missing wiring, and incomplete implementations discovered during code review.
Fix these before progressing to new phases.

**Last reviewed:** 2026-02-28

---

## Status Summary

| ID | Status | Description |
|----|--------|-------------|
| BUG-01 | FIXED | Column naming mismatch in migrations — migrations already use snake_case |
| BUG-02 | FIXED | `parameter` table name — migration already creates `parameters` (plural) |
| BUG-03 | FIXED | `fromto` column name — migration already uses `from_value` |
| BUG-04 | FIXED | `monitoring` and `dashboard` use `Factory.ForSchema()` pattern correctly |
| BUG-05 | FIXED | `GetLogFlags` exists on `ParameterRepo`, called from execution and dispatcher |
| BUG-06 | FIXED | `compileWorkflow()` called on Create/Save; `POST /compile` endpoint exists |
| BUG-07 | FIXED | `DiffStagingVsMain` now normalizes to identical struct types before hashing |
| BUG-08 | FIXED | `Rollback` handler extracts `workflowName` from path; route includes `{workflowName}` |
| BUG-09 | FIXED | `ReportMetrics` gRPC handler implemented in `grpc_server.go` |
| BUG-10 | FIXED | `handler/sequence.go` exists with CRUD routes |
| BUG-11 | OPEN (low) | `pkg/httpclient` built but unused — can be integrated when needed |
| BUG-12 | FIXED | `SCHEDULE_APPLY_NOW` handled in `service/workflow.go` Save path |
| BUG-13 | FIXED | `handler/client.go` exists with Get and SchedulingEligible routes |
| BUG-14 | FIXED | `logLevel` validation present in `compile.go` |
| BUG-15 | FIXED | Root wrapper node (actionType="" + actionName="") caused CRITICAL compile error and would have been dispatched to Java bridge |

---

## Open Items (non-blocking)

### BUG-11: `pkg/httpclient` not used anywhere

**Files:** `pkg/httpclient/httpclient.go`

The internal HTTP client (which injects `senior-api-key` and `senior-client-prefix` headers) is built but never imported or used. All outbound HTTP calls in the executor and events emitter construct their own `http.Client`.

**Priority:** Low — not a runtime bug; can be integrated when adding outbound HTTP actions.

---

## Code Quality Notes (not bugs)

### Dead code: `ChainRunner.WriteMonitoringLine` and `ChainRunner.WriteStacktrace`

**Files:** `internal/executor/chain.go` (methods near end of file)

These methods exist on ChainRunner and use `c.monitor` (a fixed-schema monitor), but they are never called externally. The `JavaBridgeClient` has its own `writeLogLines` and `writeStacktrace` methods that correctly resolve schema per-client via `monFactory.ForSchema()`. The ChainRunner methods are dead code and could be removed in a cleanup pass.

### Sequence Reset response type

**Files:** `internal/handler/sequence.go:71`

Fixed: Reset now returns `map[string]any{"status": "reset", "value": body.Value}` with `value` as `int64`, consistent with the Next endpoint's response type.

---

## Fixes Applied This Session

### BUG-07 — DiffStagingVsMain hash comparison (FIXED)

**File:** `internal/service/workflow.go`

The `DiffStagingVsMain` method was hashing different struct types (`WorkflowStaging` vs `WorkflowDefinition`) which had different field names (`KeyValues` vs no such field) and different timestamp handling. This meant two identical workflows would always appear "changed."

**Fix:** Added `toDefinitionFromStaging()` and `toDefinitionFromMain()` normalization functions that both produce `WorkflowDefinition` structs with zeroed timestamps before hashing. Updated `DiffStagingVsMain` and `DiffBodyVsStaging` to use these.

### BUG-08 — Rollback handler missing workflowName (FIXED)

**Files:** `internal/handler/workflow.go`, `cmd/server/main.go`

The `Rollback` handler passed `""` for workflowName to `RollbackStaging`. The route also lacked the `{workflowName}` path parameter.

**Fix:**
1. Handler extracts `workflowName` via `r.PathValue("workflowName")`
2. Route updated to `POST /{clientPrefix}/workflows/historic/rollback/{workflowName}/{id}`

### Sequence Reset response type (FIXED)

**File:** `internal/handler/sequence.go`

Changed Reset response from `map[string]string` (value as string) to `map[string]any` (value as int64) for consistency with the Next endpoint.

### BUG-15 — Root wrapper node blocked workflow creation (FIXED)

**Files:** `internal/executor/compile.go`, `internal/executor/chain.go`

The `starteraction` JSON has a root wrapper node with `actionType: null` and `actionName: null`. This is intentional — it is a container that holds workflow-level auth metadata (`wsAuthorizationType`, `wsAuthorizationToken`, `restMethod`), not a real action.

`compile.go` was flagging this as CRITICAL (`action has no actionType`), blocking workflow creation. `chain.go` `RunChain` would also have tried to dispatch this null-type node to the Java bridge.

**Fix:** Both files now skip the root wrapper when `actionType == ""` AND `actionName == ""` before processing the chain.
