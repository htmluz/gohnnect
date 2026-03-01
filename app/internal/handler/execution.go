package handler

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"gohnnect.internal/gohnnect/internal/dashboard"
	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/executor"
	"gohnnect.internal/gohnnect/internal/metrics"
	"gohnnect.internal/gohnnect/internal/monitoring"
	"gohnnect.internal/gohnnect/internal/repository"
	"gohnnect.internal/gohnnect/internal/tracing"
)

// Execution handles REST-triggered workflow execution.
type Execution struct {
	workflowRepo  *repository.WorkflowRepo
	paramRepo     *repository.ParameterRepo
	runner        *executor.ChainRunner
	monFactory    *monitoring.Factory
	dashFactory   *dashboard.Factory
	registry      *executor.CancelRegistry
	defaultSchema string
	logger        *slog.Logger
	metrics       *metrics.Recorder
	tracing       *tracing.Provider
}

// NewExecution creates an Execution handler.
func NewExecution(
	workflowRepo *repository.WorkflowRepo,
	paramRepo *repository.ParameterRepo,
	runner *executor.ChainRunner,
	monFactory *monitoring.Factory,
	dashFactory *dashboard.Factory,
	registry *executor.CancelRegistry,
	defaultSchema string,
	logger *slog.Logger,
) *Execution {
	return &Execution{
		workflowRepo:  workflowRepo,
		paramRepo:     paramRepo,
		runner:        runner,
		monFactory:    monFactory,
		dashFactory:   dashFactory,
		registry:      registry,
		defaultSchema: defaultSchema,
		logger:        logger,
	}
}

// SetObservability attaches Prometheus metrics and OTEL tracing to the handler.
func (h *Execution) SetObservability(m *metrics.Recorder, tp *tracing.Provider) {
	h.metrics = m
	h.tracing = tp
}

// Execute handles POST /{clientPrefix}/{workflowName}.
func (h *Execution) Execute(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")

	schema := h.schemaFor(clientPrefix)

	// Create per-request monitor and dashboard scoped to the correct tenant schema.
	mon := h.monFactory.ForSchema(schema)
	dash := h.dashFactory.ForSchema(schema)

	wf, err := h.workflowRepo.GetByName(r.Context(), schema, clientPrefix, workflowName)
	if err != nil {
		if err == repository.ErrNotFound {
			writeError(w, http.StatusNotFound, "workflow not found", "NOT_FOUND")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal error", "INTERNAL_ERROR")
		return
	}

	if wf.Active != domain.ActiveStatusYes {
		writeError(w, http.StatusServiceUnavailable, "workflow is inactive", "WORKFLOW_INACTIVE")
		return
	}

	// Read body (10 MB hard cap).
	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body", "BAD_REQUEST")
		return
	}
	body := string(bodyBytes)

	// Build execution context.
	execCtx := make(executor.ExecutionContext)
	executor.InjectRESTContext(execCtx, r, body, wf)

	// Apply timeout.
	timeout := time.Duration(wf.Timeout) * time.Second
	if timeout <= 0 {
		timeout = domain.DefaultTimeout * time.Second
	}
	runCtx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	// Start OTEL root span for this workflow execution.
	if h.tracing != nil && h.tracing.Enabled() {
		var span trace.Span
		runCtx, span = h.tracing.StartSpan(runCtx, "workflow:"+workflowName,
			trace.WithAttributes(
				attribute.String("workflow.name", workflowName),
				attribute.String("workflow.client", clientPrefix),
				attribute.String("workflow.type", "REST"),
			),
		)
		defer span.End()
	}

	// Record workflow start metrics.
	if h.metrics != nil {
		h.metrics.RecordWorkflowStart(clientPrefix, workflowName)
	}
	execStart := time.Now()

	// Create monitoring process.
	now := time.Now().UTC()
	const processType = "REST"
	processID := monitoring.GenerateProcessID(processType, now)

	proc := &domain.MonitoringProcess{
		MonitoringProcessID:   processID,
		ProcessType:           processType,
		IntegrationIdentifier: fmt.Sprintf("%s/%s", clientPrefix, workflowName),
		ResultStatus:          domain.MonitoringStatusRunning,
		StartDateTime:         now,
		IsJob:                 false,
		ClientPrefix:          clientPrefix,
	}
	if mErr := mon.CreateProcess(runCtx, proc); mErr != nil {
		h.logger.Warn("execution: create monitoring process failed", "error", mErr)
	}

	// Register for external kill.
	h.registry.Register(processID, cancel)
	defer h.registry.Deregister(processID)

	// Dashboard start.
	_ = dash.RecordStart(runCtx, clientPrefix, workflowName, processType, now)

	// Parse chain.
	first, parseErr := executor.ParseActionChain(wf.StarterAction)
	if parseErr != nil || first == nil {
		end := time.Now().UTC()
		_ = mon.FinishProcess(r.Context(), processID, domain.MonitoringStatusFatal, end)
		_ = dash.RecordEnd(r.Context(), clientPrefix, workflowName, processType, domain.MonitoringStatusFatal, end)
		if h.metrics != nil {
			h.metrics.RecordWorkflowEnd(clientPrefix, workflowName, "fatal", time.Since(execStart))
		}
		writeError(w, http.StatusInternalServerError, "failed to parse workflow chain", "CHAIN_PARSE_ERROR")
		return
	}

	opts := executor.RunOptions{
		Workflow:    wf,
		ProcessID:   processID,
		ProcessType: processType,
		LogFlags:    h.resolveLogFlags(r.Context(), schema, clientPrefix, processType, workflowName),
	}

	result, runErr := h.runner.RunChain(runCtx, execCtx, first, opts)

	end := time.Now().UTC()
	finalStatus := resolveExecStatus(runErr)
	_ = mon.FinishProcess(r.Context(), processID, finalStatus, end)
	_ = dash.RecordEnd(r.Context(), clientPrefix, workflowName, processType, finalStatus, end)

	// Record workflow end metrics.
	if h.metrics != nil {
		h.metrics.RecordWorkflowEnd(clientPrefix, workflowName, string(finalStatus), time.Since(execStart))
	}

	// Map run error to HTTP response.
	if runErr != nil {
		switch sig := runErr.(type) {
		case *domain.ReturnSignal:
			result = sig.Value
			// fall through to write result below
		case *domain.CancelledSignal:
			w.WriteHeader(499)
			return
		case *domain.ValidationErrorSignal:
			status := sig.Status
			if status == 0 {
				status = http.StatusBadRequest
			}
			if sig.APIFormat {
				writeError(w, status, sig.Message, "VALIDATION_ERROR")
			} else {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(sig.Message))
			}
			return
		default:
			writeError(w, http.StatusInternalServerError, runErr.Error(), "EXECUTION_ERROR")
			return
		}
	}

	writeExecutionResult(w, result)
}

// writeExecutionResult writes the chain result to the HTTP response.
func writeExecutionResult(w http.ResponseWriter, result any) {
	if result == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	switch v := result.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
			w.Header().Set("Content-Type", "application/json")
		} else {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(v))
	default:
		writeJSON(w, http.StatusOK, result)
	}
}

// resolveExecStatus maps a run error to a MonitoringStatus.
func resolveExecStatus(err error) domain.MonitoringStatus {
	if err == nil {
		return domain.MonitoringStatusSuccess
	}
	switch err.(type) {
	case *domain.ReturnSignal:
		return domain.MonitoringStatusSuccess
	case *domain.CancelledSignal:
		return domain.MonitoringStatusCancelled
	default:
		return domain.MonitoringStatusError
	}
}

// schemaFor derives the DB schema for a client prefix.
func (h *Execution) schemaFor(clientPrefix string) string {
	if h.defaultSchema != "" {
		return h.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// resolveLogFlags looks up the per-workflow log-suppression flags from the parameters table.
// Any lookup failure is silently ignored — the zero value (log everything) is safe.
func (h *Execution) resolveLogFlags(ctx context.Context, schema, clientPrefix, processType, integrationID string) executor.WorkflowLogFlags {
	ignoreLog, ignoreInfo, ignoreDebug, err := h.paramRepo.GetLogFlags(ctx, schema, clientPrefix, processType, integrationID)
	if err != nil {
		h.logger.Warn("execution: failed to resolve log flags", "error", err)
		return executor.WorkflowLogFlags{}
	}
	return executor.WorkflowLogFlags{
		IgnoreLog:   ignoreLog,
		IgnoreInfo:  ignoreInfo,
		IgnoreDebug: ignoreDebug,
	}
}
