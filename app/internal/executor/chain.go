package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/metrics"
	"gohnnect.internal/gohnnect/internal/monitoring"
	"gohnnect.internal/gohnnect/internal/tracing"
)

// ActionNode is the deserialised form of a single node in the starterAction JSON chain.
// Only the fields the chain walker itself needs are decoded here; all other fields
// are forwarded opaquely to the Java executor as raw JSON.
type ActionNode struct {
	ActionName        string          `json:"actionName"`
	ActionDescription string          `json:"actionDescription"`
	ActionType        string          `json:"actionType"`
	DisableLogs       bool            `json:"disableLogs"`
	DisableAction     bool            `json:"disableAction"`
	Canceled          bool            `json:"canceled"`
	LogLevel          domain.LogLevel `json:"logLevel"`

	// NextAction and AlternativeAction are the two chain pointers.
	NextAction        *ActionNode `json:"nextAction"`
	AlternativeAction *ActionNode `json:"alternativeAction"`

	// Raw holds the original JSON bytes so the full node config can be forwarded to the executor.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON custom decoder that preserves the raw bytes of the node.
func (a *ActionNode) UnmarshalJSON(data []byte) error {
	// Use an alias to avoid infinite recursion.
	type Alias ActionNode
	var tmp Alias
	if err := json.Unmarshal(data, &tmp); err != nil {
		return err
	}
	*a = ActionNode(tmp)
	a.Raw = json.RawMessage(data)
	return nil
}

// JavaBridge is the interface the chain walker uses to dispatch a single action
// to the Java executor. It is implemented by JavaBridgeClient (Phase 9).
// Using an interface here enables testing with a mock bridge.
type JavaBridge interface {
	// Execute sends one action to the Java executor and returns its result.
	// The returned error is one of the domain flow-control signal types, or an *ActionError,
	// or nil on normal completion.
	//
	// On normal completion, output is the JSON-serialised action output value.
	// The bridge also appends any log lines from the executor response to the
	// monitoring store directly.
	Execute(ctx context.Context, req JavaBridgeRequest) (output string, err error)

	// ListActions retrieves all available actions from a Java executor.
	ListActions(ctx context.Context, clientPrefix string) ([]ActionInfo, error)
}

// ActionInfo contains metadata about an action.
type ActionInfo struct {
	ActionType  string `json:"actionType"`
	Category    string `json:"category"`
	Description string `json:"description"`
	InputSchema string `json:"inputSchema"`
	IsNative    bool   `json:"isNative"`
}

// JavaBridgeRequest carries everything needed to execute one action remotely.
type JavaBridgeRequest struct {
	ActionNode   *ActionNode
	ExecCtx      ExecutionContext
	ClientPrefix string
	LogLevel     domain.LogLevel
	ProcessID    string // monitoring process ID, for correlation
}

// ChainRunner orchestrates a full workflow execution by walking the action chain.
type ChainRunner struct {
	bridge        JavaBridge
	monFactory    *monitoring.Factory
	cancelReg     *CancelRegistry
	nativeActions *ActionRegistry
	metrics       *metrics.Recorder
	tracing       *tracing.Provider
}

// NewChainRunner creates a ChainRunner wired to the given bridge, monitoring factory,
// cancel registry, and native action registry. If nativeActions is nil, all actions
// are dispatched to the Java bridge.
func NewChainRunner(bridge JavaBridge, monFactory *monitoring.Factory, cancelReg *CancelRegistry, nativeActions *ActionRegistry) *ChainRunner {
	return &ChainRunner{
		bridge:        bridge,
		monFactory:    monFactory,
		cancelReg:     cancelReg,
		nativeActions: nativeActions,
	}
}

// SetObservability attaches Prometheus metrics and OTEL tracing to the runner.
// Must be called before RunChain if observability is desired.
func (c *ChainRunner) SetObservability(m *metrics.Recorder, tp *tracing.Provider) {
	c.metrics = m
	c.tracing = tp
}

// RunOptions carries per-execution configuration for RunChain.
type RunOptions struct {
	Workflow    *domain.Workflow
	ProcessID   string
	ProcessType string
}

// RunChain walks the full action chain described by starterAction, mutates execCtx
// with each action's output, and returns the final result value or a flow signal.
//
// Possible return values:
//   - (value, nil)               — chain completed normally; value is the last action output
//   - (value, *ReturnSignal)     — chain ended via FinalizeExecutionAction / ReturnValueAction
//   - (nil, *ValidationErrorSignal) — chain aborted by a validation error
//   - (nil, *CancelledSignal)    — chain cancelled externally or via action.canceled
//   - (nil, *ActionError)        — unexpected action failure (HTTP 400)
func (c *ChainRunner) RunChain(
	ctx context.Context,
	execCtx ExecutionContext,
	first *ActionNode,
	opts RunOptions,
) (any, error) {
	// The starterAction root node is a wrapper with no actionType and no actionName.
	// It carries workflow-level auth metadata but is never dispatched itself.
	// Execution starts at its NextAction.
	if first != nil && first.ActionType == "" && first.ActionName == "" {
		first = first.NextAction
	}

	// Store the first action in context so GoTo can restart from the head.
	execCtx[CtxKeyFirstAction] = first

	result, err := c.walkChain(ctx, execCtx, first, opts)
	return result, err
}

// walkChain performs the recursive/iterative chain walk.
func (c *ChainRunner) walkChain(
	ctx context.Context,
	execCtx ExecutionContext,
	node *ActionNode,
	opts RunOptions,
) (any, error) {
	for node != nil {
		// Check for external cancellation between each action.
		select {
		case <-ctx.Done():
			return nil, &domain.CancelledSignal{}
		default:
		}

		// Skip disabled actions.
		if node.DisableAction {
			node = node.NextAction
			continue
		}

		// Honor action-level canceled flag.
		if node.Canceled {
			return nil, &domain.CancelledSignal{}
		}

		// Resolve effective log level for this action.
		// Per-action logLevel overrides the workflow-level logLevel (INHERIT = fall back to workflow).
		effectiveLevel := ResolveEffectiveLevel(node.LogLevel, opts.Workflow.LogLevel)

		// Execute the action.
		output, err := c.executeAction(ctx, execCtx, node, opts, effectiveLevel)
		if err != nil {
			switch sig := err.(type) {
			case *domain.ReturnSignal:
				// FinalizeExecutionAction / ReturnValueAction — end chain, return value.
				return sig.Value, sig
			case *domain.GoToSignal:
				// Jump to a named action.  Re-walk from the first action in the chain.
				firstNode, _ := execCtx[CtxKeyFirstAction].(*ActionNode)
				if firstNode == nil {
					return nil, &domain.ActionError{
						ActionName:   node.ActionName,
						WorkflowName: opts.Workflow.WorkflowName,
						ClientPrefix: opts.Workflow.ClientPrefix,
						LogID:        opts.ProcessID,
						Cause:        fmt.Errorf("GoTo target %q: firstAction not set in context", sig.Target),
					}
				}
				if sig.LastReturn != nil {
					execCtx["lastReturn"] = sig.LastReturn
				}
				target := findAction(firstNode, sig.Target)
				if target == nil {
					return nil, &domain.ActionError{
						ActionName:   node.ActionName,
						WorkflowName: opts.Workflow.WorkflowName,
						ClientPrefix: opts.Workflow.ClientPrefix,
						LogID:        opts.ProcessID,
						Cause:        fmt.Errorf("GoTo: action %q not found in chain", sig.Target),
					}
				}
				return c.walkChain(ctx, execCtx, target, opts)
			case *domain.ContinueSignal, *domain.BreakSignal:
				// These are only valid inside loop bodies; propagate upward.
				return nil, sig
			case *domain.ValidationErrorSignal:
				return nil, sig
			case *domain.CancelledSignal:
				return nil, sig
			case *domain.ActionError:
				return nil, sig
			default:
				// Any other error is wrapped as an ActionError.
				return nil, &domain.ActionError{
					ActionName:   node.ActionName,
					WorkflowName: opts.Workflow.WorkflowName,
					ClientPrefix: opts.Workflow.ClientPrefix,
					LogID:        opts.ProcessID,
					Cause:        err,
				}
			}
		}

		// Store output in context.
		if output != nil && node.ActionName != "" {
			execCtx[node.ActionName] = output
			execCtx["lastReturn"] = output
		}

		node = node.NextAction
	}

	return execCtx["lastReturn"], nil
}

// executeAction delegates one action to a Go-native handler if registered, otherwise
// falls back to the Java bridge.
func (c *ChainRunner) executeAction(
	ctx context.Context,
	execCtx ExecutionContext,
	node *ActionNode,
	opts RunOptions,
	effectiveLevel domain.LogLevel,
) (any, error) {
	// Start an OTEL span for this action.
	if c.tracing != nil && c.tracing.Enabled() {
		var span trace.Span
		ctx, span = c.tracing.StartSpan(ctx, "action:"+node.ActionName,
			trace.WithAttributes(
				attribute.String("action.name", node.ActionName),
				attribute.String("action.type", node.ActionType),
				attribute.String("workflow", opts.Workflow.WorkflowName),
				attribute.String("client", opts.Workflow.ClientPrefix),
			),
		)
		defer span.End()
	}

	// Apply token substitution to the raw action config before dispatch.
	resolvedConfig := resolveTokensInRaw(node.Raw, execCtx)

	// Extract just this action's config (without nextAction chain) for cleaner logging.
	actionInput := extractActionConfig(resolvedConfig)

	if !node.DisableLogs {
		c.WriteMonitoringLine(ctx, opts.ProcessID, opts.Workflow.ClientPrefix, domain.LogLevelDebug, effectiveLevel, "Action Start: "+node.ActionName, node.ActionName, node.ActionType)
		c.WriteMonitoringLine(ctx, opts.ProcessID, opts.Workflow.ClientPrefix, domain.LogLevelDebug, effectiveLevel, "Action Input: "+actionInput, node.ActionName, node.ActionType)
	}

	// --- Native action dispatch ---
	// Check the registry for a Go-native implementation before hitting the Java bridge.
	if c.nativeActions != nil {
		if native := c.nativeActions.Lookup(node.ActionType); native != nil {
			// Inject chain walker reference for actions that need sub-chain execution.
			if aware, ok := native.(ChainWalkerAware); ok {
				aware.SetChainWalker(c)
			}
			// Inject RunOptions and the current ActionNode so complex native actions
			// (For, ForMap, TryCatch) can access alternativeAction and walk sub-chains.
			execCtx[CtxKeyRunOptions] = &opts
			execCtx[CtxKeyCurrentNode] = node
			output, err := native.Execute(ctx, resolvedConfig, execCtx)

			if !node.DisableLogs {
				c.WriteMonitoringLine(ctx, opts.ProcessID, opts.Workflow.ClientPrefix, domain.LogLevelDebug, effectiveLevel, fmt.Sprintf("Action Output: %v", output), node.ActionName, node.ActionType)
			}

			// Clean up injected keys.
			delete(execCtx, CtxKeyRunOptions)
			delete(execCtx, CtxKeyCurrentNode)
			// Record action metrics.
			if c.metrics != nil {
				status := "ok"
				if err != nil {
					status = "error"
				}
				c.metrics.RecordActionExecution(node.ActionType, status)
			}
			return output, err
		}
	}

	// --- Java bridge fallback ---
	if !node.DisableLogs {
		c.WriteMonitoringLine(ctx, opts.ProcessID, opts.Workflow.ClientPrefix, domain.LogLevelDebug, effectiveLevel, "Action Input (Java): "+actionInput, node.ActionName, node.ActionType)
	}

	req := JavaBridgeRequest{
		ActionNode:   node,
		ExecCtx:      execCtx,
		ClientPrefix: opts.Workflow.ClientPrefix,
		LogLevel:     effectiveLevel,
		ProcessID:    opts.ProcessID,
	}
	// Override the action config with the token-resolved version.
	req.ActionNode = cloneNodeWithRawConfig(node, resolvedConfig)

	outputStr, err := c.bridge.Execute(ctx, req)
	if err != nil {
		if c.metrics != nil {
			c.metrics.RecordActionExecution(node.ActionType, "error")
		}
		return nil, err
	}

	// Record successful action execution.
	if c.metrics != nil {
		c.metrics.RecordActionExecution(node.ActionType, "ok")
	}

	// Deserialise the JSON output string into a Go value.
	if outputStr == "" {
		return nil, nil
	}
	var parsed any
	if jsonErr := json.Unmarshal([]byte(outputStr), &parsed); jsonErr != nil {
		// Not valid JSON — treat as plain string.
		parsed = outputStr
	}
	return parsed, nil
}

// resolveTokensInRaw applies token substitution to all string values within the
// raw JSON bytes of an action node's configuration.
//
// We do this by round-tripping through map[string]any and applying ResolveTokens
// on every string value, then re-serialising.
func resolveTokensInRaw(raw json.RawMessage, ctx ExecutionContext) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	resolveStringsInMap(m, ctx)
	out, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return out
}

// resolveStringsInMap walks a map recursively and applies ResolveTokens to every string.
func resolveStringsInMap(m map[string]any, ctx ExecutionContext) {
	for k, v := range m {
		switch t := v.(type) {
		case string:
			m[k] = ResolveTokens(t, ctx)
		case map[string]any:
			resolveStringsInMap(t, ctx)
		case []any:
			resolveStringsInSlice(t, ctx)
		}
	}
}

// extractActionConfig returns a clean JSON string of just the current action's config,
// stripping out the nextAction and alternativeAction chains to avoid noise.
func extractActionConfig(raw json.RawMessage) string {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return string(raw)
	}
	// Remove the chain pointers to get just this action's config.
	delete(m, "nextAction")
	delete(m, "alternativeAction")
	out, err := json.Marshal(m)
	if err != nil {
		return string(raw)
	}
	return string(out)
}

func resolveStringsInSlice(s []any, ctx ExecutionContext) {
	for i, v := range s {
		switch t := v.(type) {
		case string:
			s[i] = ResolveTokens(t, ctx)
		case map[string]any:
			resolveStringsInMap(t, ctx)
		case []any:
			resolveStringsInSlice(t, ctx)
		}
	}
}

// cloneNodeWithRawConfig returns a shallow copy of node with Raw replaced by resolvedRaw.
func cloneNodeWithRawConfig(node *ActionNode, resolvedRaw json.RawMessage) *ActionNode {
	clone := *node
	clone.Raw = resolvedRaw
	return &clone
}

// findAction searches the full chain (including nested alternativeAction branches)
// for a node whose ActionName equals target, using depth-first traversal.
func findAction(head *ActionNode, target string) *ActionNode {
	if head == nil {
		return nil
	}
	if head.ActionName == target {
		return head
	}
	// Search alternativeAction first (loop body or else-branch).
	if found := findAction(head.AlternativeAction, target); found != nil {
		return found
	}
	return findAction(head.NextAction, target)
}

// ParseActionChain deserialises the workflow's starterAction JSON into an ActionNode tree.
func ParseActionChain(raw json.RawMessage) (*ActionNode, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var node ActionNode
	if err := json.Unmarshal(raw, &node); err != nil {
		return nil, fmt.Errorf("chain: parse starterAction: %w", err)
	}
	return &node, nil
}

// WriteMonitoringLine is a convenience helper that writes a monitoring line only
// if the line's level passes the effective level filter.
func (c *ChainRunner) WriteMonitoringLine(
	ctx context.Context,
	processID, clientPrefix string,
	level domain.LogLevel,
	effectiveLevel domain.LogLevel,
	message string,
	actionName, actionType string,
) {
	if !ShouldLog(level, effectiveLevel) {
		return
	}
	msg := message
	if len(msg) > domain.MaxMessageBytes {
		msg = msg[:domain.MaxMessageBytes-14] + "...[truncated]"
	}
	line := &domain.MonitoringLine{
		Timestamp:           time.Now().UTC(),
		Level:               level,
		Message:             msg,
		ClientPrefix:        clientPrefix,
		MonitoringProcessID: processID,
		ActionName:          actionName,
		ActionType:          actionType,
	}
	if c.monFactory != nil {
		_, _ = c.monFactory.ForClientPrefix(clientPrefix).AddLine(ctx, line)
	}
}

// WriteStacktrace writes an ERROR monitoring line plus a details blob for a Java stacktrace.
func (c *ChainRunner) WriteStacktrace(
	ctx context.Context,
	processID, clientPrefix string,
	shortErr, stacktrace string,
	actionName, actionType string,
) {
	if c.monFactory == nil {
		return
	}
	mon := c.monFactory.ForClientPrefix(clientPrefix)
	line := &domain.MonitoringLine{
		Timestamp:           time.Now().UTC(),
		Level:               domain.LogLevelError,
		Message:             shortErr,
		HasDetails:          true,
		ClientPrefix:        clientPrefix,
		MonitoringProcessID: processID,
		ActionName:          actionName,
		ActionType:          actionType,
	}
	lineID, err := mon.AddLine(ctx, line)
	if err != nil {
		return
	}

	// Parse the exception class and message from shortErr (format "Class: message").
	exClass, exMsg := parseShortError(shortErr)
	details := map[string]any{
		"type":            "java_stacktrace",
		"exception_class": exClass,
		"message":         exMsg,
		"stacktrace":      stacktrace,
	}
	_ = mon.AddDetails(ctx, lineID, details)
}

func parseShortError(s string) (class, msg string) {
	idx := strings.IndexByte(s, ':')
	if idx < 0 {
		return s, ""
	}
	return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx+1:])
}

// WalkSubChain implements ChainWalker. It allows native actions (ForAction,
// ForMapAction, TryCatchAction) to walk sub-chains (alternativeAction branches).
func (c *ChainRunner) WalkSubChain(ctx context.Context, execCtx ExecutionContext, first *ActionNode, opts RunOptions) (any, error) {
	return c.walkChain(ctx, execCtx, first, opts)
}

// ParseSignal converts the ExecuteResponse.signal string from the Java executor
// into the corresponding Go domain signal type.
//
// Signal string grammar:
//
//	""                                 → nil (normal completion)
//	RETURN:<json-value>                → *ReturnSignal
//	GOTO:<actionName>                  → *GoToSignal
//	CONTINUE                           → *ContinueSignal
//	BREAK                              → *BreakSignal
//	VALIDATION_ERROR:<status>:<msg>    → *ValidationErrorSignal
//	CANCELED                           → *CancelledSignal
//	ERROR:<message>                    → error (plain)
func ParseSignal(sig string) error {
	if sig == "" {
		return nil
	}
	switch {
	case sig == "CONTINUE":
		return &domain.ContinueSignal{}
	case sig == "BREAK":
		return &domain.BreakSignal{}
	case sig == "CANCELED":
		return &domain.CancelledSignal{}
	case strings.HasPrefix(sig, "RETURN:"):
		payload := sig[len("RETURN:"):]
		var val any
		if err := json.Unmarshal([]byte(payload), &val); err != nil {
			val = payload // treat as string if not valid JSON
		}
		return &domain.ReturnSignal{Value: val}
	case strings.HasPrefix(sig, "GOTO:"):
		return &domain.GoToSignal{Target: sig[len("GOTO:"):]}
	case strings.HasPrefix(sig, "VALIDATION_ERROR:"):
		rest := sig[len("VALIDATION_ERROR:"):]
		parts := strings.SplitN(rest, ":", 2)
		status := 400
		msg := rest
		if len(parts) == 2 {
			if n, err := strconv.Atoi(parts[0]); err == nil {
				status = n
			}
			msg = parts[1]
		}
		return &domain.ValidationErrorSignal{Status: status, Message: msg}
	case strings.HasPrefix(sig, "ERROR:"):
		return fmt.Errorf("%s", sig[len("ERROR:"):])
	default:
		return fmt.Errorf("unknown signal: %s", sig)
	}
}
