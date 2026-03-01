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

## Next Steps

- [x] **Fix LogLevel Configuration:** Fixed. The hardcoded `effectiveLevel = domain.LogLevelDebug` override in `chain.go:executeAction` was removed. The `LogFlags` / `ResolveEffectiveLevel` / `ShouldLog` pipeline now works correctly end-to-end.
- [x] **Replace parameter-based log level with `log_level` column:** Migration `014_add_workflow_log_level` applied. `LogLevel` field added to all domain structs. All repository SQL updated. `resolveLogFlags` / `paramRepo` removed from handler and dispatcher.
- [x] **Fix monitoring schema bug:** `ChainRunner.monitor` replaced with `monFactory *monitoring.Factory`. `ForClientPrefix()` added to factory. All monitoring writes now derive schema from `clientPrefix` at execution time.
- [x] **Native Go action smoke tests (tests 1–8):** All 8 test workflows created and verified. 91 native Go actions across 11 categories all produce 3 DEBUG monitoring lines per action.

### Deferred (require external dependencies)

- `ParameterAction` / `ParameterCollectionAction` — require entries in `parameters` table
- `GetNextValueFromSequenceAction` — requires sequence table setup
- `FromToAction` family — require `from_to` table
- HTTP actions (`WebServiceRestAction` etc.) — require credential/integration config
- Database actions — require DB connector config
- Java bridge actions — require a Java executor registered in `executor_registry` (pool `community`)

---

## Open Non-Blocking Items

### BUG-11: `pkg/httpclient` not used anywhere

**Files:** `pkg/httpclient/httpclient.go`

The internal HTTP client (which injects `senior-api-key` and `senior-client-prefix` headers) is built but never imported or used. All outbound HTTP calls in the executor and events emitter construct their own `http.Client`.

**Priority:** Low — not a runtime bug; can be integrated when adding outbound HTTP actions.

---

## Known Bugs (all resolved)

See [BUGS.md](BUGS.md) — all bugs BUG-01 through BUG-15 are fixed. Only BUG-11 remains open as a low-priority code quality item.
