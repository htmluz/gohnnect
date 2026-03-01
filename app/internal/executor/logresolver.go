package executor

import (
	"gohnnect.internal/gohnnect/internal/domain"
)

// logLevelOrder maps LogLevel values to a numeric order for comparison.
// Higher number = more severe. Used to decide whether a line passes the filter.
var logLevelOrder = map[domain.LogLevel]int{
	domain.LogLevelDebug: 0,
	domain.LogLevelInfo:  1,
	domain.LogLevelWarn:  2,
	domain.LogLevelError: 3,
	domain.LogLevelFatal: 4,
}

// ResolveEffectiveLevel returns the effective log level for a single action.
//
// If the action has an explicit logLevel (not INHERIT and not empty) it wins.
// Otherwise the workflow-level logLevel is used.
// If the workflow level is also empty/INHERIT, DEBUG is assumed (log everything).
func ResolveEffectiveLevel(actionLogLevel, workflowLogLevel domain.LogLevel) domain.LogLevel {
	switch actionLogLevel {
	case domain.LogLevelDebug, domain.LogLevelInfo, domain.LogLevelWarn,
		domain.LogLevelError, domain.LogLevelFatal:
		return actionLogLevel
	}
	// Action is INHERIT or empty — fall back to workflow level.
	switch workflowLogLevel {
	case domain.LogLevelDebug, domain.LogLevelInfo, domain.LogLevelWarn,
		domain.LogLevelError, domain.LogLevelFatal:
		return workflowLogLevel
	}
	// Workflow is also unset — default to DEBUG (log everything).
	return domain.LogLevelDebug
}

// ShouldLog returns true if a log line at lineLevel should be written given the
// resolved effectiveLevel for the current action.
func ShouldLog(lineLevel, effectiveLevel domain.LogLevel) bool {
	lineOrd, ok := logLevelOrder[lineLevel]
	if !ok {
		return true
	}
	effOrd, ok := logLevelOrder[effectiveLevel]
	if !ok {
		return true
	}
	return lineOrd >= effOrd
}
