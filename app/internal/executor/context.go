// Package executor contains the action chain walker and Java bridge.
package executor

import (
	"net/http"
	"encoding/json"

	"gohnnect.internal/gohnnect/internal/domain"
)

// ExecutionContext is the mutable map passed through every action during execution.
// It mirrors the Java Map<String, Object> contract exactly.
type ExecutionContext map[string]any

// Internal context keys that are injected but stripped before logging/serialisation.
const (
	// CtxKeyMonitoringLog is the monitoring logger instance.
	CtxKeyMonitoringLog = "mlog"
	// CtxKeyFirstAction holds the first action node reference (used by GoTo).
	CtxKeyFirstAction = "firstAction"
	// CtxKeyObjectMapper mirrors the Java objectMapper key (unused natively; reserved).
	CtxKeyObjectMapper = "objectMapper"
	// CtxKeyApplicationContext mirrors the Java applicationContext key (reserved).
	CtxKeyApplicationContext = "applicationContext"
	// CtxKeyRunOptions holds the current *RunOptions (used by complex native actions).
	CtxKeyRunOptions = "_runOptions"
	// CtxKeyCurrentNode holds the current *ActionNode being executed (used by complex native actions
	// that need access to alternativeAction for sub-chain walking).
	CtxKeyCurrentNode = "_currentNode"
)

// InternalKeys is the set of context keys that must never appear in serialised
// context sent to the Java executor or in monitoring log output.
var InternalKeys = map[string]bool{
	CtxKeyMonitoringLog:      true,
	CtxKeyFirstAction:        true,
	CtxKeyObjectMapper:       true,
	CtxKeyApplicationContext: true,
	CtxKeyRunOptions:         true,
	CtxKeyCurrentNode:        true,
}

// InjectRESTContext populates an ExecutionContext with the keys required for a
// REST-triggered workflow execution.
func InjectRESTContext(ctx ExecutionContext, r *http.Request, body string, wf *domain.Workflow) {
	// Flatten headers into map[string]string (last value wins for duplicates).
	headers := make(map[string]string, len(r.Header))
	for k, vs := range r.Header {
		if len(vs) > 0 {
			headers[k] = vs[0]
		}
	}

	// Flatten query params into map[string][]string.
	params := make(map[string][]string, len(r.URL.Query()))
	for k, vs := range r.URL.Query() {
		params[k] = vs
	}

	var bodyMap map[string]any
	if body != "" && json.Unmarshal([]byte(body), &bodyMap) == nil {
		ctx["body"] = bodyMap
	} else {
		ctx["body"] = body
	}

	ctx["params"] = params
	ctx["headers"] = headers
	ctx["method"] = r.Method
	ctx["client"] = wf.ClientPrefix
	ctx["nomeMetodo"] = wf.WorkflowName
	ctx["workflow"] = wf
	ctx["lastReturn"] = nil
}

// InjectJOBContext populates an ExecutionContext with the keys required for a
// JOB-triggered workflow execution.
func InjectJOBContext(ctx ExecutionContext, wf *domain.Workflow) {
	ctx["client"] = wf.ClientPrefix
	ctx["nomeMetodo"] = wf.WorkflowName
	ctx["workflow"] = wf
	ctx["urlReintegrate"] = wf.URLReintegrate
	ctx["lastReturn"] = nil
}

// SerializableSnapshot returns a shallow copy of the context with internal keys
// removed. Safe to JSON-serialise and send to the Java executor.
func SerializableSnapshot(ctx ExecutionContext) ExecutionContext {
	out := make(ExecutionContext, len(ctx))
	for k, v := range ctx {
		if !InternalKeys[k] {
			out[k] = v
		}
	}
	return out
}
