package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gohnnect.internal/gohnnect/internal/config"
	"gohnnect.internal/gohnnect/internal/dashboard"
	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/events"
	"gohnnect.internal/gohnnect/internal/executor"
	"gohnnect.internal/gohnnect/internal/executor/actions"
	"gohnnect.internal/gohnnect/internal/handler"
	"gohnnect.internal/gohnnect/internal/metrics"
	"gohnnect.internal/gohnnect/internal/middleware"
	"gohnnect.internal/gohnnect/internal/monitoring"
	"gohnnect.internal/gohnnect/internal/queue"
	"gohnnect.internal/gohnnect/internal/repository"
	"gohnnect.internal/gohnnect/internal/scheduler"
	"gohnnect.internal/gohnnect/internal/service"
	"gohnnect.internal/gohnnect/internal/tracing"
	"gohnnect.internal/gohnnect/migrations"
)

func main() {
	// ---- Config ----------------------------------------------------------------
	cfg := config.Load()

	// ---- Logger ----------------------------------------------------------------
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))

	// ---- Migrations ------------------------------------------------------------
	if err := db.RunMigrations(migrations.FS, ".", cfg.DSURL); err != nil {
		panic(fmt.Sprintf("migrations failed: %v", err))
	}
	logger.Info("migrations applied")

	// ---- Database pool ---------------------------------------------------------
	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DSURL)
	if err != nil {
		panic(fmt.Sprintf("db connect failed: %v", err))
	}
	defer pool.Close()
	logger.Info("database connected")

	// ---- Events emitter --------------------------------------------------------
	emitter := events.New(cfg.SCURL, logger)

	// ---- Repositories ----------------------------------------------------------
	versionStore := repository.NewDBVersionStore(pool)
	workflowRepo := repository.NewWorkflowRepo(pool, versionStore)
	scheduleRepo := repository.NewScheduleRepo(pool)
	clientRepo := repository.NewClientRepo(pool)
	credentialRepo := repository.NewCredentialRepo(pool)
	parameterRepo := repository.NewParameterRepo(pool)
	fromtoRepo := repository.NewFromToRepo(pool)
	sequenceRepo := repository.NewSequenceRepo(pool)
	aiCatalogRepo := repository.NewAICatalogRepo(pool)
	monitoringRepo := repository.NewMonitoringRepo(pool)
	executorRepo := repository.NewExecutorRepo(pool)
	queueRepo := repository.NewQueueRepo(pool)
	crudDatabaseRepo := repository.NewCrudDatabaseRepo(pool)

	// ---- Monitor & Dashboard ---------------------------------------------------
	monFactory := monitoring.NewFactory(pool)
	dashFactory := dashboard.NewFactory(pool)

	// ---- Executor --------------------------------------------------------------
	cancelRegistry := executor.NewCancelRegistry()
	nativeActions := executor.NewActionRegistry()
	actions.RegisterAll(nativeActions)
	extDBConnector := service.NewExternalDBConnector()
	dbActionConnector := service.NewDatabaseActionConnector(
		crudDatabaseRepo, credentialRepo, extDBConnector, cfg.CryptoPasswd, cfg.DefaultSchema,
	)
	actions.RegisterWithDeps(nativeActions, &actions.Deps{
		ParameterRepo:  parameterRepo,
		SequenceRepo:   sequenceRepo,
		FromToRepo:     fromtoRepo,
		CredentialRepo: credentialRepo,
		DBConnector:    dbActionConnector,
		CryptoPasswd:   cfg.CryptoPasswd,
		DefaultSchema:  cfg.DefaultSchema,
	})
	bridge := executor.NewJavaBridgeClient(executorRepo, monFactory, logger)
	chainRunner := executor.NewChainRunner(bridge, monFactory, cancelRegistry, nativeActions)
	logger.Info("native actions registered", "count", nativeActions.Len())

	// ---- Observability (Prometheus + OTEL) -------------------------------------
	metricsRec := metrics.New(cfg.MetricsEnabled)
	if cfg.MetricsEnabled {
		logger.Info("prometheus metrics enabled")
	}
	tracingProvider, err := tracing.Init(ctx, cfg.OTELServiceName, cfg.OTELExporterEndpoint)
	if err != nil {
		panic(fmt.Sprintf("tracing init failed: %v", err))
	}
	if cfg.OTELExporterEndpoint != "" {
		logger.Info("otel tracing enabled", "endpoint", cfg.OTELExporterEndpoint)
	}

	// Wire observability into executor components.
	chainRunner.SetObservability(metricsRec, tracingProvider)
	bridge.SetObservability(metricsRec, tracingProvider)

	// ---- gRPC server (inbound: executor pods → Go) -----------------------------
	grpcAddr := fmt.Sprintf(":%d", cfg.GRPCPort)
	grpcSrv, grpcLis, err := executor.StartGRPCServer(grpcAddr, executorRepo, "public", logger)
	if err != nil {
		panic(fmt.Sprintf("grpc server init failed: %v", err))
	}
	logger.Info("grpc server starting", "addr", grpcAddr)
	go func() {
		if err := grpcSrv.Serve(grpcLis); err != nil {
			logger.Error("grpc server error", "error", err)
		}
	}()

	// ---- Services --------------------------------------------------------------
	workflowSvc := service.NewWorkflowService(
		workflowRepo, scheduleRepo, emitter, cfg.ScheduleApplyNow, cfg.DefaultSchema, logger,
	)
	credentialSvc := service.NewCredentialService(
		credentialRepo, emitter, cfg.CryptoPasswd, cfg.DefaultSchema, logger,
	)
	parameterSvc := service.NewParameterService(
		parameterRepo, emitter, cfg.CryptoPasswd, cfg.DefaultSchema, logger,
	)
	fromtoSvc := service.NewFromToService(fromtoRepo, emitter, cfg.DefaultSchema, logger)
	sequenceSvc := service.NewSequenceService(sequenceRepo, cfg.DefaultSchema, logger)
	aiCatalogSvc := service.NewAICatalogService(aiCatalogRepo, emitter, cfg.DefaultSchema, logger)
	crudDatabaseSvc := service.NewCrudDatabaseService(
		crudDatabaseRepo, credentialRepo, emitter, cfg.CryptoPasswd, cfg.DefaultSchema, logger,
	)
	exportImportSvc := service.NewExportImportService(
		workflowRepo, credentialRepo, parameterRepo, cfg.CryptoPasswd, cfg.DefaultSchema, logger,
	)

	// ---- Handlers --------------------------------------------------------------
	workflowH := handler.NewWorkflow(workflowSvc, versionStore)
	credentialH := handler.NewCredential(credentialSvc)
	parameterH := handler.NewParameter(parameterSvc)
	fromtoH := handler.NewFromTo(fromtoSvc)
	aiCatalogH := handler.NewAICatalog(aiCatalogSvc)
	sequenceH := handler.NewSequence(sequenceSvc)
	monitoringH := handler.NewMonitoring(monitoringRepo, cfg.DefaultSchema)
	executorH := handler.NewExecutor(executorRepo, "public")
	executorH.SetActionRegistry(nativeActions)
	executorH.SetBridge(bridge, logger)
	clientH := handler.NewClient(clientRepo, cfg.DefaultSchema)
	executionH := handler.NewExecution(workflowRepo, chainRunner, monFactory, dashFactory, cancelRegistry, cfg.DefaultSchema, logger)
	executionH.SetObservability(metricsRec, tracingProvider)
	killH := handler.NewKill(cancelRegistry)
	crudDatabaseH := handler.NewCrudDatabase(crudDatabaseSvc)
	exportImportH := handler.NewExportImport(exportImportSvc)

	// ---- Auth ------------------------------------------------------------------
	authProvider := middleware.NewStaticKeyAuthProvider(cfg.PlatformAPIKey, logger)

	// ---- HTTP router -----------------------------------------------------------
	mux := http.NewServeMux()

	// Health — no auth, no tenant
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Prometheus metrics — no auth
	if metricsHandler := metricsRec.Handler(); metricsHandler != nil {
		mux.Handle("GET /metrics", metricsHandler)
	}

	// --- Workflow routes --------------------------------------------------------
	mux.HandleFunc("GET /{clientPrefix}/workflows", workflowH.List)
	mux.HandleFunc("GET /{clientPrefix}/workflows/{workflowName}", workflowH.Get)
	mux.HandleFunc("POST /{clientPrefix}/workflows", workflowH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/workflows/{workflowName}", workflowH.Save)
	mux.HandleFunc("DELETE /{clientPrefix}/workflows/{workflowName}", workflowH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/workflows/apply/{workflowName}", workflowH.Apply)
	mux.HandleFunc("POST /{clientPrefix}/workflows/compile", workflowH.Compile)
	mux.HandleFunc("GET /{clientPrefix}/workflows/historic/{workflowName}", workflowH.ListHistoric)
	mux.HandleFunc("GET /{clientPrefix}/workflows/historic/read/{id}", workflowH.ReadHistoric)
	mux.HandleFunc("POST /{clientPrefix}/workflows/historic/rollback/{workflowName}/{id}", workflowH.Rollback)
	mux.HandleFunc("POST /{clientPrefix}/workflows/diff/{workflowName}", workflowH.Diff)
	mux.HandleFunc("POST /{clientPrefix}/workflows/mainDiff/{workflowName}", workflowH.MainDiff)
	mux.HandleFunc("POST /{clientPrefix}/workflows/export-item/{workflowName}", exportImportH.ExportWorkflowItem)
	mux.HandleFunc("POST /{clientPrefix}/workflows/export-all", exportImportH.ExportWorkflowAll)
	mux.HandleFunc("POST /{clientPrefix}/workflows/import-all", exportImportH.ImportWorkflowAll)

	// --- Credential routes ------------------------------------------------------
	mux.HandleFunc("GET /{clientPrefix}/credentials", credentialH.List)
	mux.HandleFunc("GET /{clientPrefix}/credentials/{name}", credentialH.Get)
	mux.HandleFunc("POST /{clientPrefix}/credentials", credentialH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/credentials/{name}", credentialH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/credentials/{name}", credentialH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/credentials/export-item/{credentialName}", exportImportH.ExportCredentialItem)
	mux.HandleFunc("POST /{clientPrefix}/credentials/export-all", exportImportH.ExportCredentialAll)
	mux.HandleFunc("POST /{clientPrefix}/credentials/import-all", exportImportH.ImportCredentialAll)

	// --- Parameter routes -------------------------------------------------------
	mux.HandleFunc("GET /{clientPrefix}/parameters", parameterH.List)
	mux.HandleFunc("GET /{clientPrefix}/parameters/{name}", parameterH.Get)
	mux.HandleFunc("POST /{clientPrefix}/parameters", parameterH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/parameters/{name}", parameterH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/parameters/{name}", parameterH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/parameters/export-item/{parameterName}", exportImportH.ExportParameterItem)
	mux.HandleFunc("POST /{clientPrefix}/parameters/export-all", exportImportH.ExportParameterAll)
	mux.HandleFunc("POST /{clientPrefix}/parameters/import-all", exportImportH.ImportParameterAll)

	// --- FromTo routes ----------------------------------------------------------
	mux.HandleFunc("GET /{clientPrefix}/fromto/{collection}", fromtoH.List)
	mux.HandleFunc("GET /{clientPrefix}/fromto/{collection}/{from}", fromtoH.Get)
	mux.HandleFunc("POST /{clientPrefix}/fromto", fromtoH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/fromto/{collection}/{from}", fromtoH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/fromto/{collection}/{from}", fromtoH.Delete)

	// --- AI Catalog routes ------------------------------------------------------
	mux.HandleFunc("GET /{clientPrefix}/ai-catalog", aiCatalogH.List)
	mux.HandleFunc("GET /{clientPrefix}/ai-catalog/{id}", aiCatalogH.Get)
	mux.HandleFunc("POST /{clientPrefix}/ai-catalog", aiCatalogH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/ai-catalog/{id}", aiCatalogH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/ai-catalog/{id}", aiCatalogH.Delete)

	// --- CrudDatabase routes ---------------------------------------------------
	mux.HandleFunc("GET /{clientPrefix}/cruddatabase", crudDatabaseH.List)
	mux.HandleFunc("GET /{clientPrefix}/cruddatabase/{tenant}", crudDatabaseH.Get)
	mux.HandleFunc("POST /{clientPrefix}/cruddatabase", crudDatabaseH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/cruddatabase/{tenant}", crudDatabaseH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/cruddatabase/{tenant}", crudDatabaseH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/cruddatabase/test-connection", crudDatabaseH.TestConnection)
	mux.HandleFunc("GET /cruddatabase/classnames", crudDatabaseH.Classnames)

	// --- Sequence routes --------------------------------------------------------
	mux.HandleFunc("GET /{clientPrefix}/sequences/{identifier}", sequenceH.Get)
	mux.HandleFunc("POST /{clientPrefix}/sequences/{identifier}/next", sequenceH.Next)
	mux.HandleFunc("PUT /{clientPrefix}/sequences/{identifier}", sequenceH.Reset)
	mux.HandleFunc("DELETE /{clientPrefix}/sequences/{identifier}", sequenceH.Delete)

	// --- Monitoring routes (read-only) ------------------------------------------
	mux.HandleFunc("GET /{clientPrefix}/monitoring", monitoringH.List)
	mux.HandleFunc("GET /{clientPrefix}/monitoring/by-workflow/{workflow}", monitoringH.ListByWorkflow)
	mux.HandleFunc("GET /{clientPrefix}/monitoring/{id}", monitoringH.Get)

	// --- Executor internal routes (no auth) -------------------------------------
	mux.HandleFunc("GET /common/executor/pools", executorH.ListPools)
	mux.HandleFunc("GET /common/executor/registry", executorH.ListExecutors)
	mux.HandleFunc("POST /common/executor/register", executorH.Register)
	mux.HandleFunc("POST /common/executor/metrics", executorH.Metrics)
	mux.HandleFunc("GET /common/executor/pool/{clientPrefix}", executorH.GetTenantPool)
	mux.HandleFunc("PUT /common/executor/pool/{clientPrefix}", executorH.AssignTenantPool)
	mux.HandleFunc("GET /common/executor/native-actions", executorH.ListNativeActions)
	mux.HandleFunc("GET /common/executor/all-actions", executorH.ListAllActions)

	// --- Client routes (read-only, no auth) -------------------------------------
	mux.HandleFunc("GET /common/clients/{urlPrefix}", clientH.Get)
	mux.HandleFunc("GET /common/clients/{urlPrefix}/scheduling-eligible", clientH.SchedulingEligible)

	// --- Execution routes -------------------------------------------------------
	// REST execution: POST /{clientPrefix}/{workflowName}
	// Must be registered after more-specific routes to avoid ambiguity.
	mux.HandleFunc("POST /{clientPrefix}/{workflowName}", executionH.Execute)

	// Kill: PUT /common/kill/{clientPrefix}/{id}
	mux.HandleFunc("PUT /common/kill/{clientPrefix}/{id}", killH.Cancel)

	// ---- Apply middleware -------------------------------------------------------
	root := middleware.Chain(
		mux,
		middleware.CORS(),
		middleware.Recovery(logger),
		middleware.Logger(logger),
		middleware.TenantResolution(),
		middleware.Auth(authProvider),
	)

	// ---- Background workers ----------------------------------------------------
	workerCtx, workerCancel := context.WithCancel(ctx)
	defer workerCancel()

	// Queue dispatcher.
	dispatcher := queue.NewDispatcher(
		queueRepo, workflowRepo, chainRunner, monFactory, dashFactory, cancelRegistry,
		cfg.QueuePollInterval, cfg.DefaultSchema, logger,
	)
	dispatcher.SetObservability(metricsRec, tracingProvider)
	go dispatcher.Run(workerCtx)

	// Job scheduler.
	sched := scheduler.New(scheduleRepo, clientRepo, queueRepo, cfg.DefaultSchema, logger)
	go sched.Run(workerCtx)

	// ---- HTTP server -----------------------------------------------------------
	addr := fmt.Sprintf(":%d", cfg.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      root,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.Info("server starting", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	<-quit
	logger.Info("shutdown signal received")

	// Stop background workers first.
	workerCancel()

	// Close Java bridge connections.
	bridge.Close()

	// Close external DB connections.
	dbActionConnector.Close()

	// Flush pending OTEL spans and shut down tracing.
	if err := tracingProvider.Shutdown(context.Background()); err != nil {
		logger.Error("tracing shutdown failed", "error", err)
	}

	// Stop gRPC server gracefully.
	grpcSrv.GracefulStop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
	logger.Info("server stopped")
}
