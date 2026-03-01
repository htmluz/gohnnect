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

// WorkflowLogFlags carries the per-execution verbosity flags loaded from the
// tenant parameter store at execution start. These are backward-compatible keys
// stored in the parameters table under the names:
//   - ignoreLog.{processType}.{integrationIdentifier}   → suppress all non-ERROR logs
//   - ignoreInfo.{processType}.{integrationIdentifier}  → suppress INFO (effective: WARN)
//   - ignoreDebug.{processType}.{integrationIdentifier} → suppress DEBUG (effective: INFO)
//
// When none are set the effective workflow level is DEBUG (everything passes).
type WorkflowLogFlags struct {
	IgnoreLog   bool // true → effective level ERROR
	IgnoreInfo  bool // true → effective level WARN
	IgnoreDebug bool // true → effective level INFO (default behaviour for most workflows)
}

// WorkflowEffectiveLevel returns the baseline log level for a workflow execution
// derived from the tenant parameter flags.
func WorkflowEffectiveLevel(flags WorkflowLogFlags) domain.LogLevel {
	switch {
	case flags.IgnoreLog:
		return domain.LogLevelError
	case flags.IgnoreInfo:
		return domain.LogLevelWarn
	case flags.IgnoreDebug:
		return domain.LogLevelInfo
	default:
		return domain.LogLevelDebug
	}
}

// ResolveEffectiveLevel returns the effective log level for a single action.
//
// Resolution algorithm (per DEVELOPMENT.md):
//
//	effectiveLevel(action) =
//	  if action.logLevel != INHERIT → action.logLevel
//	  else                          → WorkflowEffectiveLevel(flags)
func ResolveEffectiveLevel(actionLogLevel domain.LogLevel, flags WorkflowLogFlags) domain.LogLevel {
	switch actionLogLevel {
	case domain.LogLevelDebug, domain.LogLevelInfo, domain.LogLevelWarn,
		domain.LogLevelError, domain.LogLevelFatal:
		return actionLogLevel
	default:
		// INHERIT or empty string → fall back to workflow level
		return WorkflowEffectiveLevel(flags)
	}
}

// ShouldLog returns true if a log line at lineLevel should be written given the
// resolved effectiveLevel for the current action.
func ShouldLog(lineLevel, effectiveLevel domain.LogLevel) bool {
	lineOrd, ok := logLevelOrder[lineLevel]
	if !ok {
		// Unknown level — allow through to avoid silently dropping lines.
		return true
	}
	effOrd, ok := logLevelOrder[effectiveLevel]
	if !ok {
		return true
	}
	return lineOrd >= effOrd
}
