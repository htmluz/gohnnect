// Package metrics provides Prometheus metric collectors for the Gohnnect application.
// All metrics are opt-in: when disabled, the exported Recorder is a no-op so
// instrumentation call sites do not need nil checks.
package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Recorder wraps all Prometheus metric collectors.
// When metrics are disabled a zero-value Recorder acts as a no-op.
type Recorder struct {
	enabled bool

	// Workflow execution lifecycle.
	WorkflowExecutionsTotal       *prometheus.CounterVec
	WorkflowExecutionDurationSecs *prometheus.HistogramVec
	WorkflowActive                *prometheus.GaugeVec

	// Per-action counters.
	ActionExecutionsTotal *prometheus.CounterVec

	// Database query timing (external DB actions).
	DBQueryDurationSecs *prometheus.HistogramVec

	// Java bridge calls.
	JavaBridgeCallsTotal *prometheus.CounterVec
}

// New creates and registers Prometheus collectors.
// If enabled is false it returns a no-op Recorder that silently ignores all calls.
func New(enabled bool) *Recorder {
	r := &Recorder{enabled: enabled}
	if !enabled {
		return r
	}

	r.WorkflowExecutionsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "workflow_executions_total",
			Help: "Total number of workflow executions",
		},
		[]string{"client", "workflow", "status"},
	)

	r.WorkflowExecutionDurationSecs = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "workflow_execution_duration_seconds",
			Help:    "Duration of workflow executions in seconds",
			Buckets: prometheus.ExponentialBuckets(0.01, 2, 16), // 10ms → ~327s
		},
		[]string{"client", "workflow"},
	)

	r.WorkflowActive = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "workflow_active",
			Help: "Number of currently active (running) workflow executions",
		},
		[]string{"client", "workflow"},
	)

	r.ActionExecutionsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "action_executions_total",
			Help: "Total number of action executions",
		},
		[]string{"type", "status"},
	)

	r.DBQueryDurationSecs = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "db_query_duration_seconds",
			Help:    "Duration of external database queries in seconds",
			Buckets: prometheus.ExponentialBuckets(0.001, 2, 14), // 1ms → ~8s
		},
		[]string{"query"},
	)

	r.JavaBridgeCallsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "java_bridge_calls_total",
			Help: "Total number of Java bridge gRPC calls",
		},
		[]string{"action_type", "status"},
	)

	// Register all collectors.
	prometheus.MustRegister(
		r.WorkflowExecutionsTotal,
		r.WorkflowExecutionDurationSecs,
		r.WorkflowActive,
		r.ActionExecutionsTotal,
		r.DBQueryDurationSecs,
		r.JavaBridgeCallsTotal,
	)

	return r
}

// Enabled returns true if metrics collection is active.
func (r *Recorder) Enabled() bool {
	return r.enabled
}

// Handler returns the Prometheus metrics HTTP handler.
// Returns nil if metrics are disabled.
func (r *Recorder) Handler() http.Handler {
	if !r.enabled {
		return nil
	}
	return promhttp.Handler()
}

// --- Convenience methods that guard on enabled --------------------------------

// RecordWorkflowStart increments the active gauge and should be called when
// a workflow execution begins.
func (r *Recorder) RecordWorkflowStart(client, workflow string) {
	if !r.enabled {
		return
	}
	r.WorkflowActive.WithLabelValues(client, workflow).Inc()
}

// RecordWorkflowEnd decrements the active gauge, increments the total counter,
// and observes execution duration.
func (r *Recorder) RecordWorkflowEnd(client, workflow, status string, duration time.Duration) {
	if !r.enabled {
		return
	}
	r.WorkflowActive.WithLabelValues(client, workflow).Dec()
	r.WorkflowExecutionsTotal.WithLabelValues(client, workflow, status).Inc()
	r.WorkflowExecutionDurationSecs.WithLabelValues(client, workflow).Observe(duration.Seconds())
}

// RecordActionExecution increments the per-action counter.
func (r *Recorder) RecordActionExecution(actionType, status string) {
	if !r.enabled {
		return
	}
	r.ActionExecutionsTotal.WithLabelValues(actionType, status).Inc()
}

// RecordDBQuery observes external database query duration.
func (r *Recorder) RecordDBQuery(queryLabel string, duration time.Duration) {
	if !r.enabled {
		return
	}
	r.DBQueryDurationSecs.WithLabelValues(queryLabel).Observe(duration.Seconds())
}

// RecordJavaBridgeCall increments the Java bridge counter.
func (r *Recorder) RecordJavaBridgeCall(actionType, status string) {
	if !r.enabled {
		return
	}
	r.JavaBridgeCallsTotal.WithLabelValues(actionType, status).Inc()
}
