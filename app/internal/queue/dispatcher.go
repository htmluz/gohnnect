// Package queue provides the DB-backed execution queue dispatcher.
// The Dispatcher polls execution_queue for PENDING items, claims them,
// and executes the workflow via the ChainRunner.
package queue

import (
	"context"
	"encoding/json"
	"fmt"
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
	"gohnnect.internal/gohnnect/internal/monitoring" //nolint:depguard
	"gohnnect.internal/gohnnect/internal/repository"
	"gohnnect.internal/gohnnect/internal/tracing"
)

// Dispatcher polls execution_queue and runs claimed items to completion.
type Dispatcher struct {
	queueRepo    *repository.QueueRepo
	workflowRepo *repository.WorkflowRepo
	paramRepo    *repository.ParameterRepo
	runner       *executor.ChainRunner
	monFactory   *monitoring.Factory
	dashFactory  *dashboard.Factory
	registry     *executor.CancelRegistry
	logger       *slog.Logger
	metrics      *metrics.Recorder
	tracing      *tracing.Provider

	pollInterval  time.Duration
	defaultSchema string
	batchSize     int
}

// NewDispatcher creates a Dispatcher.
func NewDispatcher(
	queueRepo *repository.QueueRepo,
	workflowRepo *repository.WorkflowRepo,
	paramRepo *repository.ParameterRepo,
	runner *executor.ChainRunner,
	monFactory *monitoring.Factory,
	dashFactory *dashboard.Factory,
	registry *executor.CancelRegistry,
	pollInterval time.Duration,
	defaultSchema string,
	logger *slog.Logger,
) *Dispatcher {
	return &Dispatcher{
		queueRepo:     queueRepo,
		workflowRepo:  workflowRepo,
		paramRepo:     paramRepo,
		runner:        runner,
		monFactory:    monFactory,
		dashFactory:   dashFactory,
		registry:      registry,
		pollInterval:  pollInterval,
		defaultSchema: defaultSchema,
		batchSize:     10,
		logger:        logger,
	}
}

// SetObservability attaches Prometheus metrics and OTEL tracing to the dispatcher.
func (d *Dispatcher) SetObservability(m *metrics.Recorder, tp *tracing.Provider) {
	d.metrics = m
	d.tracing = tp
}

// Run starts the poll loop. It blocks until ctx is cancelled.
func (d *Dispatcher) Run(ctx context.Context) {
	ticker := time.NewTicker(d.pollInterval)
	defer ticker.Stop()

	d.logger.Info("queue dispatcher started", "interval", d.pollInterval)
	for {
		select {
		case <-ctx.Done():
			d.logger.Info("queue dispatcher stopping")
			return
		case <-ticker.C:
			d.poll(ctx)
		}
	}
}

// poll claims a batch of PENDING items and executes each in its own goroutine.
func (d *Dispatcher) poll(ctx context.Context) {
	// We need to know all schemas to poll. For simplicity we use the public
	// schema to find all distinct client_prefix values and then poll per schema.
	// As an optimisation, we poll the default schema (or "public") if it's set.
	schema := d.resolveSchema("")
	items, err := d.queueRepo.ClaimBatch(ctx, schema, d.batchSize)
	if err != nil {
		d.logger.Warn("queue.poll: claim batch failed", "error", err)
		return
	}
	for _, item := range items {
		go d.process(ctx, item)
	}
}

// process executes one queue item.
func (d *Dispatcher) process(ctx context.Context, item domain.ExecutionQueueItem) {
	schema := d.resolveSchema(item.ClientPrefix)

	// Create per-execution monitor and dashboard scoped to the correct tenant schema.
	mon := d.monFactory.ForSchema(schema)
	dash := d.dashFactory.ForSchema(schema)

	wf, err := d.workflowRepo.GetByName(ctx, schema, item.ClientPrefix, item.WorkflowName)
	if err != nil {
		d.logger.Warn("dispatcher: workflow not found",
			"client", item.ClientPrefix, "workflow", item.WorkflowName, "error", err)
		_ = d.queueRepo.MarkFailed(ctx, schema, item.ID)
		return
	}

	// Build execution context from payload.
	execCtx := make(executor.ExecutionContext)
	if len(item.Payload) > 0 {
		var seed map[string]any
		if jsonErr := json.Unmarshal(item.Payload, &seed); jsonErr == nil {
			for k, v := range seed {
				execCtx[k] = v
			}
		}
	}
	executor.InjectJOBContext(execCtx, wf)

	// Parse action chain.
	first, err := executor.ParseActionChain(wf.StarterAction)
	if err != nil || first == nil {
		d.logger.Warn("dispatcher: parse action chain failed",
			"client", item.ClientPrefix, "workflow", item.WorkflowName, "error", err)
		_ = d.queueRepo.MarkFailed(ctx, schema, item.ID)
		return
	}

	// Determine timeout.
	timeout := time.Duration(wf.Timeout) * time.Second
	if timeout <= 0 {
		timeout = domain.DefaultTimeout * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Start OTEL root span for this workflow execution.
	if d.tracing != nil && d.tracing.Enabled() {
		var span trace.Span
		runCtx, span = d.tracing.StartSpan(runCtx, "workflow:"+item.WorkflowName,
			trace.WithAttributes(
				attribute.String("workflow.name", item.WorkflowName),
				attribute.String("workflow.client", item.ClientPrefix),
				attribute.String("workflow.type", "JOB"),
			),
		)
		defer span.End()
	}

	// Record workflow start metrics.
	if d.metrics != nil {
		d.metrics.RecordWorkflowStart(item.ClientPrefix, item.WorkflowName)
	}
	execStart := time.Now()

	// Create monitoring process.
	now := time.Now().UTC()
	processType := "JOB"
	processID := monitoring.GenerateProcessID(processType, now)

	proc := &domain.MonitoringProcess{
		MonitoringProcessID:   processID,
		ProcessType:           processType,
		IntegrationIdentifier: fmt.Sprintf("%s/%s", item.ClientPrefix, item.WorkflowName),
		ResultStatus:          domain.MonitoringStatusRunning,
		StartDateTime:         now,
		IsJob:                 true,
		ClientPrefix:          item.ClientPrefix,
	}
	if mErr := mon.CreateProcess(runCtx, proc); mErr != nil {
		d.logger.Warn("dispatcher: create monitoring process failed", "error", mErr)
	}

	// Register cancellation.
	d.registry.Register(processID, cancel)
	defer d.registry.Deregister(processID)

	// Record dashboard start.
	_ = dash.RecordStart(runCtx, item.ClientPrefix, item.WorkflowName, processType, now)

	opts := executor.RunOptions{
		Workflow:    wf,
		ProcessID:   processID,
		ProcessType: processType,
		LogFlags:    d.resolveLogFlags(ctx, schema, item.ClientPrefix, processType, item.WorkflowName),
	}

	_, runErr := d.runner.RunChain(runCtx, execCtx, first, opts)

	end := time.Now().UTC()
	finalStatus := d.resolveStatus(runErr)

	// Finish monitoring.
	_ = mon.FinishProcess(ctx, processID, finalStatus, end)

	// Record dashboard end.
	_ = dash.RecordEnd(ctx, item.ClientPrefix, item.WorkflowName, processType, finalStatus, end)

	// Record workflow end metrics.
	if d.metrics != nil {
		d.metrics.RecordWorkflowEnd(item.ClientPrefix, item.WorkflowName, string(finalStatus), time.Since(execStart))
	}

	if runErr == nil || isFinalSuccess(runErr) {
		_ = d.queueRepo.MarkDone(ctx, schema, item.ID)
		_ = d.workflowRepo.ResetFailureCount(ctx, schema, item.ClientPrefix, item.WorkflowName)
	} else {
		_ = d.queueRepo.RequeueIfRetriable(ctx, schema, item.ID)
		d.handleFailure(ctx, schema, wf)
	}
}

// handleFailure increments the consecutive failure count and optionally deactivates the workflow.
func (d *Dispatcher) handleFailure(ctx context.Context, schema string, wf *domain.Workflow) {
	newCount := wf.ConsecutiveFailureCount + 1
	deactivate := wf.MaxFailuresBeforeDeactivation > 0 && newCount >= wf.MaxFailuresBeforeDeactivation
	_ = d.workflowRepo.UpdateFailureCount(ctx, schema, wf.ClientPrefix, wf.WorkflowName, newCount, deactivate)

	// Fire the reintegrate URL if configured.
	if wf.URLReintegrate != "" {
		go d.postReintegrate(wf.URLReintegrate, wf.ClientPrefix, wf.WorkflowName)
	}
}

// postReintegrate fires a best-effort POST to the urlReintegrate endpoint.
func (d *Dispatcher) postReintegrate(url, clientPrefix, workflowName string) {
	body := fmt.Sprintf(`{"clientPrefix":%q,"workflowName":%q}`,
		clientPrefix, workflowName)
	resp, err := http.Post(url, "application/json", strings.NewReader(body)) //nolint:noctx
	if err != nil {
		d.logger.Warn("dispatcher: reintegrate POST failed", "url", url, "error", err)
		return
	}
	_ = resp.Body.Close()
}

// resolveLogFlags looks up the per-workflow log-suppression flags from the parameters table.
// Lookup failures are silently swallowed — the zero value (log everything) is safe.
func (d *Dispatcher) resolveLogFlags(ctx context.Context, schema, clientPrefix, processType, integrationID string) executor.WorkflowLogFlags {
	ignoreLog, ignoreInfo, ignoreDebug, err := d.paramRepo.GetLogFlags(ctx, schema, clientPrefix, processType, integrationID)
	if err != nil {
		d.logger.Warn("dispatcher: failed to resolve log flags", "error", err)
		return executor.WorkflowLogFlags{}
	}
	return executor.WorkflowLogFlags{
		IgnoreLog:   ignoreLog,
		IgnoreInfo:  ignoreInfo,
		IgnoreDebug: ignoreDebug,
	}
}

// resolveSchema returns the DB schema for a given clientPrefix.
func (d *Dispatcher) resolveSchema(clientPrefix string) string {
	if d.defaultSchema != "" {
		return d.defaultSchema
	}
	if clientPrefix == "" {
		return "public"
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// resolveStatus maps a chain run error to a MonitoringStatus.
func (d *Dispatcher) resolveStatus(err error) domain.MonitoringStatus {
	if err == nil {
		return domain.MonitoringStatusSuccess
	}
	switch err.(type) {
	case *domain.ReturnSignal:
		return domain.MonitoringStatusSuccess
	case *domain.CancelledSignal:
		return domain.MonitoringStatusCancelled
	case *domain.ValidationErrorSignal:
		return domain.MonitoringStatusError
	default:
		return domain.MonitoringStatusError
	}
}

// isFinalSuccess returns true when err is a ReturnSignal (normal chain end with return).
func isFinalSuccess(err error) bool {
	_, ok := err.(*domain.ReturnSignal)
	return ok
}
