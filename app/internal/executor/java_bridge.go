package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/executor/pb"
	"gohnnect.internal/gohnnect/internal/metrics"
	"gohnnect.internal/gohnnect/internal/monitoring"
	"gohnnect.internal/gohnnect/internal/repository"
	"gohnnect.internal/gohnnect/internal/tracing"
)

// JavaBridgeClient is the production implementation of JavaBridge.
// It maintains one *grpc.ClientConn per registered executor address and uses
// round-robin pool selection per tenant.
type JavaBridgeClient struct {
	executorRepo *repository.ExecutorRepo
	monFactory   *monitoring.Factory
	logger       *slog.Logger

	// connMu protects conns.
	connMu sync.Mutex
	conns  map[string]*grpc.ClientConn // address → connection

	// roundRobin tracks the next index to use per pool.
	rrMu       sync.Mutex
	roundRobin map[string]int // poolName → next index

	// schema is always "public" — executor tables are platform-wide.
	schema string

	// Observability (optional, set via SetObservability).
	metrics *metrics.Recorder
	tracing *tracing.Provider
}

// NewJavaBridgeClient creates a JavaBridgeClient.
func NewJavaBridgeClient(
	executorRepo *repository.ExecutorRepo,
	monFactory *monitoring.Factory,
	logger *slog.Logger,
) *JavaBridgeClient {
	return &JavaBridgeClient{
		executorRepo: executorRepo,
		monFactory:   monFactory,
		logger:       logger,
		conns:        make(map[string]*grpc.ClientConn),
		roundRobin:   make(map[string]int),
		schema:       "public",
	}
}

// SetObservability attaches Prometheus metrics and OTEL tracing to the bridge.
func (b *JavaBridgeClient) SetObservability(m *metrics.Recorder, tp *tracing.Provider) {
	b.metrics = m
	b.tracing = tp
}

// Execute dispatches one action to the Java executor pool assigned to the tenant.
//
// Selection logic:
//  1. Look up tenant → pool (default: "community").
//  2. List HEALTHY executors in that pool.
//  3. Pick one via round-robin.
//  4. Send the gRPC Execute call.
//  5. On transport failure: mark UNHEALTHY, retry on next available executor.
//  6. On signal: parse and return the domain signal type.
func (b *JavaBridgeClient) Execute(ctx context.Context, req JavaBridgeRequest) (string, error) {
	poolName, err := b.executorRepo.GetPoolForTenant(ctx, b.schema, req.ClientPrefix)
	if err != nil {
		poolName = domain.DefaultRoutingKey
	}

	executors, err := b.executorRepo.ListHealthyByPool(ctx, b.schema, poolName)
	if err != nil || len(executors) == 0 {
		return "", &domain.ActionError{
			ActionName:   req.ActionNode.ActionName,
			ClientPrefix: req.ClientPrefix,
			LogID:        req.ProcessID,
			Cause:        fmt.Errorf("no healthy executors in pool %q", poolName),
		}
	}

	// Build the gRPC request.
	ctxJSON, err := b.serializeContext(req.ExecCtx)
	if err != nil {
		return "", &domain.ActionError{
			ActionName:   req.ActionNode.ActionName,
			ClientPrefix: req.ClientPrefix,
			LogID:        req.ProcessID,
			Cause:        fmt.Errorf("serialize context: %w", err),
		}
	}

	grpcReq := &pb.ExecuteRequest{
		ActionType:   req.ActionNode.ActionType,
		ActionConfig: string(req.ActionNode.Raw),
		Context:      ctxJSON,
		ClientPrefix: req.ClientPrefix,
		LogLevel:     string(req.LogLevel),
		TraceContext: tracing.InjectTraceContext(ctx),
	}

	// Try each executor in round-robin order; retry on transport failure.
	start := b.nextIndex(poolName, len(executors))
	for i := 0; i < len(executors); i++ {
		idx := (start + i) % len(executors)
		exec := executors[idx]

		resp, execErr := b.callExecutor(ctx, exec.Address, grpcReq)
		if execErr != nil {
			// Transport / connection error — mark unhealthy and try the next one.
			b.logger.Warn("executor call failed, marking unhealthy",
				"address", exec.Address, "error", execErr)
			_ = b.executorRepo.MarkUnhealthy(ctx, b.schema, exec.Address)
			b.closeConn(exec.Address)
			if b.metrics != nil {
				b.metrics.RecordJavaBridgeCall(req.ActionNode.ActionType, "transport_error")
			}
			continue
		}

		// Write executor-emitted log lines to monitoring.
		b.writeLogLines(ctx, resp.Logs, req.ProcessID, req.ClientPrefix,
			req.ActionNode.ActionName, req.ActionNode.ActionType, req.LogLevel)

		// Handle stacktrace from Java executor.
		if resp.Stacktrace != "" {
			// WriteStacktrace is on ChainRunner; here we write directly to monitor.
			b.writeStacktrace(ctx, req.ProcessID, req.ClientPrefix,
				resp.Error, resp.Stacktrace,
				req.ActionNode.ActionName, req.ActionNode.ActionType)
			if b.metrics != nil {
				b.metrics.RecordJavaBridgeCall(req.ActionNode.ActionType, "error")
			}
			return "", &domain.ActionError{
				ActionName:   req.ActionNode.ActionName,
				ClientPrefix: req.ClientPrefix,
				LogID:        req.ProcessID,
				Cause:        fmt.Errorf("%s", resp.Error),
			}
		}

		// Parse signal.
		if resp.Signal != "" {
			sig := ParseSignal(resp.Signal)
			if sig != nil {
				if b.metrics != nil {
					b.metrics.RecordJavaBridgeCall(req.ActionNode.ActionType, "signal")
				}
				return "", sig
			}
		}

		// Normal completion.
		if b.metrics != nil {
			b.metrics.RecordJavaBridgeCall(req.ActionNode.ActionType, "ok")
		}
		return resp.Output, nil
	}

	return "", &domain.ActionError{
		ActionName:   req.ActionNode.ActionName,
		ClientPrefix: req.ClientPrefix,
		LogID:        req.ProcessID,
		Cause:        fmt.Errorf("all executors in pool %q failed or are unhealthy", poolName),
	}
}

// callExecutor dials (or reuses) a connection and sends one Execute RPC.
func (b *JavaBridgeClient) callExecutor(ctx context.Context, address string, req *pb.ExecuteRequest) (*pb.ExecuteResponse, error) {
	conn, err := b.getOrDial(address)
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", address, err)
	}
	client := pb.NewJavaExecutorClient(conn)
	return client.Execute(ctx, req)
}

// HealthCheck calls the Health RPC on a single executor address.
func (b *JavaBridgeClient) HealthCheck(ctx context.Context, address string) (*pb.HealthResponse, error) {
	conn, err := b.getOrDial(address)
	if err != nil {
		return nil, err
	}
	client := pb.NewJavaExecutorClient(conn)
	return client.Health(ctx, &pb.HealthRequest{})
}

// getOrDial returns a cached connection or dials a new one.
func (b *JavaBridgeClient) getOrDial(address string) (*grpc.ClientConn, error) {
	b.connMu.Lock()
	defer b.connMu.Unlock()
	if conn, ok := b.conns[address]; ok {
		return conn, nil
	}
	conn, err := grpc.NewClient(address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, err
	}
	b.conns[address] = conn
	return conn, nil
}

// closeConn closes and evicts a cached connection.
func (b *JavaBridgeClient) closeConn(address string) {
	b.connMu.Lock()
	defer b.connMu.Unlock()
	if conn, ok := b.conns[address]; ok {
		_ = conn.Close()
		delete(b.conns, address)
	}
}

// Close closes all open connections. Call on shutdown.
func (b *JavaBridgeClient) Close() {
	b.connMu.Lock()
	defer b.connMu.Unlock()
	for addr, conn := range b.conns {
		_ = conn.Close()
		delete(b.conns, addr)
	}
}

// nextIndex returns the starting executor index for round-robin selection and
// increments the counter for the pool.
func (b *JavaBridgeClient) nextIndex(poolName string, total int) int {
	b.rrMu.Lock()
	defer b.rrMu.Unlock()
	idx := b.roundRobin[poolName] % total
	b.roundRobin[poolName] = (idx + 1) % total
	return idx
}

// serializeContext returns the JSON-serialised ExecutionContext with internal
// keys stripped.
func (b *JavaBridgeClient) serializeContext(ctx ExecutionContext) (string, error) {
	snap := SerializableSnapshot(ctx)
	out, err := json.Marshal(snap)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// writeLogLines writes log lines received from the Java executor into monitoring.
func (b *JavaBridgeClient) writeLogLines(
	ctx context.Context,
	lines []*pb.LogLine,
	processID, clientPrefix string,
	actionName, actionType string,
	effectiveLevel domain.LogLevel,
) {
	mon := b.monFactory.ForSchema(b.monFactory.SchemaForClient(clientPrefix))
	for _, l := range lines {
		lineLevel := domain.LogLevel(l.Level)
		if !ShouldLog(lineLevel, effectiveLevel) {
			continue
		}
		msg := l.Message
		if len(msg) > domain.MaxMessageBytes {
			msg = msg[:domain.MaxMessageBytes-14] + "...[truncated]"
		}
		ts := time.UnixMilli(l.TimestampMs).UTC()
		line := &domain.MonitoringLine{
			Timestamp:           ts,
			Level:               lineLevel,
			Message:             msg,
			ClientPrefix:        clientPrefix,
			MonitoringProcessID: processID,
			ActionName:          actionName,
			ActionType:          actionType,
		}
		_, _ = mon.AddLine(ctx, line)
	}
}

// writeStacktrace writes an ERROR monitoring line + details blob for a Java stacktrace.
func (b *JavaBridgeClient) writeStacktrace(
	ctx context.Context,
	processID, clientPrefix string,
	shortErr, stacktrace string,
	actionName, actionType string,
) {
	mon := b.monFactory.ForSchema(b.monFactory.SchemaForClient(clientPrefix))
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
	exClass, exMsg := parseShortError(shortErr)
	details := map[string]any{
		"type":            "java_stacktrace",
		"exception_class": exClass,
		"message":         exMsg,
		"stacktrace":      stacktrace,
	}
	_ = mon.AddDetails(ctx, lineID, details)
}

// ListActions retrieves all available actions from a Java executor.
func (b *JavaBridgeClient) ListActions(ctx context.Context, clientPrefix string) ([]ActionInfo, error) {
	poolName, err := b.executorRepo.GetPoolForTenant(ctx, b.schema, clientPrefix)
	if err != nil {
		poolName = domain.DefaultRoutingKey
	}

	executors, err := b.executorRepo.ListHealthyByPool(ctx, b.schema, poolName)
	if err != nil || len(executors) == 0 {
		return nil, fmt.Errorf("no healthy executors in pool %q", poolName)
	}

	// Try each executor; return first successful response.
	var lastErr error
	for _, exec := range executors {
		conn, err := b.getOrDial(exec.Address)
		if err != nil {
			lastErr = err
			continue
		}
		client := pb.NewJavaExecutorClient(conn)
		resp, err := client.ListActions(ctx, &pb.ListActionsRequest{})
		if err != nil {
			lastErr = err
			continue
		}

		result := make([]ActionInfo, 0, len(resp.Actions))
		for _, a := range resp.Actions {
			result = append(result, ActionInfo{
				ActionType:  a.ActionType,
				Category:    a.Category,
				Description: a.Description,
				InputSchema: a.InputSchema,
				IsNative:    false,
			})
		}
		return result, nil
	}
	return nil, lastErr
}
