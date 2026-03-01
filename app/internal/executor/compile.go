package executor

import (
	"gohnnect.internal/gohnnect/internal/domain"
)

// validLogLevels is the set of acceptable logLevel values on an action node.
// An empty string is also valid (treated as INHERIT).
var validLogLevels = map[domain.LogLevel]bool{
	"":                     true,
	domain.LogLevelInherit: true,
	domain.LogLevelDebug:   true,
	domain.LogLevelInfo:    true,
	domain.LogLevelWarn:    true,
	domain.LogLevelError:   true,
}

// Compile walks the full action chain and returns a list of CompileMessages.
// This is called by WorkflowService on every staging save and on apply-to-main.
//
// Severity levels (per DEVELOPMENT.md):
//   - CRITICAL: the chain cannot execute (e.g. missing actionType)
//   - ERROR:    likely runtime failure (e.g. malformed config)
//   - ALERT:    quarantined routing key — will be silently dropped
//   - INFO:     informational observations
func Compile(head *ActionNode) []domain.CompileMessage {
	if head == nil {
		return nil
	}
	var msgs []domain.CompileMessage
	// The starterAction root node is a wrapper with no actionType and no actionName.
	// It is never executed directly — the real chain starts at its NextAction.
	// Skip it here so we don't false-positive on the intentionally empty root.
	start := head
	if start.ActionType == "" && start.ActionName == "" {
		start = start.NextAction
	}
	walkCompile(start, &msgs)
	return msgs
}

// walkCompile depth-first traverses the action chain.
func walkCompile(node *ActionNode, msgs *[]domain.CompileMessage) {
	if node == nil {
		return
	}

	// Check: empty actionType is a CRITICAL error — the executor cannot dispatch.
	if node.ActionType == "" && !node.DisableAction {
		*msgs = append(*msgs, domain.CompileMessage{
			Severity:   domain.CompileSeverityCritical,
			ActionName: node.ActionName,
			Message:    "action has no actionType — executor cannot dispatch this action",
		})
	}

	// Check: routingKey == "quarantine" means the action is quarantined.
	// This is an ALERT because the action will be silently skipped at runtime.
	if node.ActionType == "quarantine" {
		*msgs = append(*msgs, domain.CompileMessage{
			Severity:   domain.CompileSeverityAlert,
			ActionName: node.ActionName,
			Message:    `action type is "quarantine" — this action will be silently dropped at runtime`,
		})
	}

	// Check: canceled flag set on an action node is informational.
	if node.Canceled {
		*msgs = append(*msgs, domain.CompileMessage{
			Severity:   domain.CompileSeverityInfo,
			ActionName: node.ActionName,
			Message:    "action is marked as canceled and will be skipped",
		})
	}

	// Check: disableAction flag.
	if node.DisableAction {
		*msgs = append(*msgs, domain.CompileMessage{
			Severity:   domain.CompileSeverityInfo,
			ActionName: node.ActionName,
			Message:    "action is disabled and will be skipped",
		})
	}

	// Check: invalid logLevel value emits an ALERT (the action will use the fallback level).
	if !validLogLevels[node.LogLevel] {
		*msgs = append(*msgs, domain.CompileMessage{
			Severity:   domain.CompileSeverityAlert,
			ActionName: node.ActionName,
			Message:    "invalid logLevel value \"" + string(node.LogLevel) + "\"; expected one of: INHERIT, DEBUG, INFO, WARN, ERROR (empty treated as INHERIT)",
		})
	}

	// Recurse into branches.
	walkCompile(node.AlternativeAction, msgs)
	walkCompile(node.NextAction, msgs)
}
