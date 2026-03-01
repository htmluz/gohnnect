package executor

import (
	"fmt"
	"io"
	"log/slog"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/executor/pb"
	"gohnnect.internal/gohnnect/internal/repository"
)

// GRPCServer is the gRPC server-side implementation of the JavaExecutor service.
// It handles the ReportMetrics client-streaming RPC, which executor pods use to
// push metrics every 30 seconds. Execute and Health are not served here — those
// are client-to-Java calls; this is the inbound direction (Java → Go).
type GRPCServer struct {
	pb.UnimplementedJavaExecutorServer

	executorRepo *repository.ExecutorRepo
	schema       string // always "public" — executor tables are platform-wide
	logger       *slog.Logger
}

// NewGRPCServer creates a GRPCServer.
func NewGRPCServer(
	executorRepo *repository.ExecutorRepo,
	schema string,
	logger *slog.Logger,
) *GRPCServer {
	if schema == "" {
		schema = "public"
	}
	return &GRPCServer{
		executorRepo: executorRepo,
		schema:       schema,
		logger:       logger,
	}
}

// ReportMetrics implements the JavaExecutorServer interface.
// Executor pods open a client-streaming RPC and push MetricsPush messages every
// 30 seconds. The Go app updates executor_registry after each push, then sends a
// single MetricsAck when the stream ends.
func (s *GRPCServer) ReportMetrics(stream pb.JavaExecutor_ReportMetricsServer) error {
	ctx := stream.Context()
	var received int

	for {
		msg, err := stream.Recv()
		if err == io.EOF {
			// Client closed the stream — send the ack.
			if sendErr := stream.SendAndClose(&pb.MetricsAck{Accepted: true}); sendErr != nil {
				return fmt.Errorf("grpc: ReportMetrics: send ack: %w", sendErr)
			}
			s.logger.Debug("ReportMetrics stream closed", "pushes", received)
			return nil
		}
		if err != nil {
			return fmt.Errorf("grpc: ReportMetrics: recv: %w", err)
		}

		received++
		params := repository.MetricsPushParams{
			Address:          msg.ExecutorAddress,
			PoolName:         msg.PoolName,
			Status:           domain.ExecutorStatus(msg.Status),
			CPUPercent:       msg.CpuPercent,
			MemoryUsedBytes:  msg.MemoryUsedBytes,
			MemoryLimitBytes: msg.MemoryLimitBytes,
			JVMHeapUsed:      msg.JvmHeapUsed,
			JVMHeapMax:       msg.JvmHeapMax,
			ThreadCount:      int(msg.ThreadCount),
		}

		if err := s.executorRepo.UpdateMetrics(ctx, s.schema, params); err != nil {
			// Log but don't abort — the executor may have restarted and not yet
			// re-registered. We should not break the stream over a missing row.
			s.logger.Warn("ReportMetrics: UpdateMetrics failed",
				"address", msg.ExecutorAddress,
				"error", err,
			)
		}
	}
}

// StartGRPCServer starts a gRPC server on the given address and returns the server
// and the listener so the caller can defer srv.GracefulStop().
// The server is non-blocking — it must be started in a goroutine by the caller.
//
// Usage in main.go:
//
//	grpcSrv, grpcListener, err := executor.StartGRPCServer(":9090", executorRepo, "public", logger)
//	if err != nil { panic(err) }
//	go func() { _ = grpcSrv.Serve(grpcListener) }()
//	defer grpcSrv.GracefulStop()
func StartGRPCServer(
	addr string,
	executorRepo *repository.ExecutorRepo,
	schema string,
	logger *slog.Logger,
) (*grpc.Server, net.Listener, error) {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("grpc: listen %s: %w", addr, err)
	}

	srv := grpc.NewServer(
		grpc.Creds(insecure.NewCredentials()),
	)
	pb.RegisterJavaExecutorServer(srv, NewGRPCServer(executorRepo, schema, logger))
	return srv, lis, nil
}
