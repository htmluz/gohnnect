# TODO — Remaining Work

> **Architecture reference:** See the split DEV-* files in this directory.
> **Phase completion status:** See [PHASES.md](PHASES.md).

All phases 0–15 are now complete. There are no outstanding required tasks.

---

## Open Non-Blocking Items

### BUG-11: `pkg/httpclient` not used anywhere

**Files:** `pkg/httpclient/httpclient.go`

The internal HTTP client (which injects `senior-api-key` and `senior-client-prefix` headers) is built but never imported or used. All outbound HTTP calls in the executor and events emitter construct their own `http.Client`.

**Priority:** Low — not a runtime bug; can be integrated when adding outbound HTTP actions.

---

## Known Bugs (all resolved)

See [BUGS.md](BUGS.md) — all bugs BUG-01 through BUG-15 are fixed. Only BUG-11 remains open as a low-priority code quality item.

## Smoke Test Results (2026-02-28)

Real workflows from `docs/workflows.csv` were loaded and smoke-tested:

- `ura-zendesk-consulta-dados-ticket` — created, compiled (0 messages), applied to main, executed
- `ura-erp-zendesk-consulta-dados-cliente-descript` — created, compiled (3 INFO: disabled actions), applied to main, executed

Both workflows fail at the **second action** (`SetValueExpressionAction`, Java bridge) with:
`"no healthy executors in pool \"community\""` — expected, no Java executor registered.

Native Go actions (`ParameterAction`, `ParameterCollectionAction`) run successfully before the bridge is hit. A `monitoring_process` record with `result_status = ERROR` is created for each attempt. This confirms:
- Staging/main lifecycle works end-to-end
- Compile validation works
- Execution handler, context injection, chain walking, and monitoring process creation all work
- The Java bridge correctly fails fast when no executor is registered

**Remaining blocker for full E2E:** A Java executor service must be registered in `executor_registry` (pool `community`) for workflows containing Java bridge actions to complete.

---

## Open Non-Blocking Items

### BUG-11: `pkg/httpclient` not used anywhere

**Files:** `pkg/httpclient/httpclient.go`

The internal HTTP client (which injects `senior-api-key` and `senior-client-prefix` headers) is built but never imported or used. All outbound HTTP calls in the executor and events emitter construct their own `http.Client`.

**Priority:** Low — not a runtime bug; can be integrated when adding outbound HTTP actions.

---

## Known Bugs (all resolved)

See [BUGS.md](BUGS.md) — all bugs BUG-01 through BUG-15 are fixed. Only BUG-11 remains open as a low-priority code quality item.
