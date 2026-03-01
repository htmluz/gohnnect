//go:build integration

// Package e2e_test contains end-to-end tests that spin up the real HTTP server
// in-process (via httptest.NewServer) connected to a live PostgreSQL instance.
//
// Prerequisites:
//
//	export TEST_DB_URL="postgres://gohnnect:gohnnect@localhost:5432/gohnnect?sslmode=disable"
//	podman run -d --name gohnnect-test-pg -e POSTGRES_USER=gohnnect -e POSTGRES_PASSWORD=gohnnect -e POSTGRES_DB=gohnnect -p 5432:5432 postgres:16-alpine
//
// Run:
//
//	go test -tags integration -v -count=1 ./internal/e2e/...
package e2e_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jackc/pgx/v5/pgxpool"

	"gohnnect.internal/gohnnect/internal/dashboard"
	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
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

// testDSN returns the TEST_DB_URL env var or skips the test.
func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DB_URL")
	if dsn == "" {
		t.Skip("TEST_DB_URL not set — skipping integration test")
	}
	return dsn
}

// newTestServer wires the full application and returns an httptest.Server.
// It runs DB migrations, creates all repos/services/handlers exactly as main.go does.
// The caller must call srv.Close() when done.
func newTestServer(t *testing.T, dsn string) *httptest.Server {
	t.Helper()

	// Run migrations against the test DB.
	require.NoError(t, db.RunMigrations(migrations.FS, ".", dsn), "migrations must apply cleanly")

	ctx := context.Background()

	pool, err := db.NewPool(ctx, dsn)
	require.NoError(t, err, "db pool")
	t.Cleanup(pool.Close)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Events emitter — point at a no-op URL; we don't test event fan-out here.
	emitter := events.New("http://127.0.0.1:0", logger)

	const defaultSchema = "public"
	const cryptoPasswd = "test-crypto-passwd-32-bytes-long!!"

	// Repositories.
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

	// Factories.
	monFactory := monitoring.NewFactory(pool)
	dashFactory := dashboard.NewFactory(pool)

	// Executor.
	cancelRegistry := executor.NewCancelRegistry()
	nativeActions := executor.NewActionRegistry()
	bridge := executor.NewJavaBridgeClient(executorRepo, monFactory, logger)
	chainRunner := executor.NewChainRunner(bridge, monFactory.ForSchema(defaultSchema), cancelRegistry, nativeActions)

	// Observability — disabled in tests (no-op recorders).
	metricsRec := metrics.New(false)
	tracingProvider, _ := tracing.Init(ctx, "gohnnect-test", "")
	chainRunner.SetObservability(metricsRec, tracingProvider)
	bridge.SetObservability(metricsRec, tracingProvider)

	t.Cleanup(bridge.Close)

	// Services.
	workflowSvc := service.NewWorkflowService(
		workflowRepo, scheduleRepo, emitter, false, defaultSchema, logger,
	)
	credentialSvc := service.NewCredentialService(
		credentialRepo, emitter, cryptoPasswd, defaultSchema, logger,
	)
	parameterSvc := service.NewParameterService(
		parameterRepo, emitter, cryptoPasswd, defaultSchema, logger,
	)
	fromtoSvc := service.NewFromToService(fromtoRepo, emitter, defaultSchema, logger)
	sequenceSvc := service.NewSequenceService(sequenceRepo, defaultSchema, logger)
	aiCatalogSvc := service.NewAICatalogService(aiCatalogRepo, emitter, defaultSchema, logger)
	crudDatabaseSvc := service.NewCrudDatabaseService(
		crudDatabaseRepo, credentialRepo, emitter, cryptoPasswd, defaultSchema, logger,
	)
	exportImportSvc := service.NewExportImportService(
		workflowRepo, credentialRepo, parameterRepo, cryptoPasswd, defaultSchema, logger,
	)

	// Handlers.
	workflowH := handler.NewWorkflow(workflowSvc, versionStore)
	credentialH := handler.NewCredential(credentialSvc)
	parameterH := handler.NewParameter(parameterSvc)
	fromtoH := handler.NewFromTo(fromtoSvc)
	aiCatalogH := handler.NewAICatalog(aiCatalogSvc)
	sequenceH := handler.NewSequence(sequenceSvc)
	monitoringH := handler.NewMonitoring(monitoringRepo, defaultSchema)
	executorH := handler.NewExecutor(executorRepo, "public")
	clientH := handler.NewClient(clientRepo, defaultSchema)
	executionH := handler.NewExecution(workflowRepo, parameterRepo, chainRunner, monFactory, dashFactory, cancelRegistry, defaultSchema, logger)
	executionH.SetObservability(metricsRec, tracingProvider)
	killH := handler.NewKill(cancelRegistry)
	crudDatabaseH := handler.NewCrudDatabase(crudDatabaseSvc)
	exportImportH := handler.NewExportImport(exportImportSvc)

	// Auth — disabled (empty key = dev mode).
	authProvider := middleware.NewStaticKeyAuthProvider("", logger)

	// Router — mirrors main.go exactly.
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Workflow routes.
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

	// Credential routes.
	mux.HandleFunc("GET /{clientPrefix}/credentials", credentialH.List)
	mux.HandleFunc("GET /{clientPrefix}/credentials/{name}", credentialH.Get)
	mux.HandleFunc("POST /{clientPrefix}/credentials", credentialH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/credentials/{name}", credentialH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/credentials/{name}", credentialH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/credentials/export-item/{credentialName}", exportImportH.ExportCredentialItem)
	mux.HandleFunc("POST /{clientPrefix}/credentials/export-all", exportImportH.ExportCredentialAll)
	mux.HandleFunc("POST /{clientPrefix}/credentials/import-all", exportImportH.ImportCredentialAll)

	// Parameter routes.
	mux.HandleFunc("GET /{clientPrefix}/parameters", parameterH.List)
	mux.HandleFunc("GET /{clientPrefix}/parameters/{name}", parameterH.Get)
	mux.HandleFunc("POST /{clientPrefix}/parameters", parameterH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/parameters/{name}", parameterH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/parameters/{name}", parameterH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/parameters/export-item/{parameterName}", exportImportH.ExportParameterItem)
	mux.HandleFunc("POST /{clientPrefix}/parameters/export-all", exportImportH.ExportParameterAll)
	mux.HandleFunc("POST /{clientPrefix}/parameters/import-all", exportImportH.ImportParameterAll)

	// FromTo routes.
	mux.HandleFunc("GET /{clientPrefix}/fromto/{collection}", fromtoH.List)
	mux.HandleFunc("GET /{clientPrefix}/fromto/{collection}/{from}", fromtoH.Get)
	mux.HandleFunc("POST /{clientPrefix}/fromto", fromtoH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/fromto/{collection}/{from}", fromtoH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/fromto/{collection}/{from}", fromtoH.Delete)

	// AI Catalog routes.
	mux.HandleFunc("GET /{clientPrefix}/ai-catalog", aiCatalogH.List)
	mux.HandleFunc("GET /{clientPrefix}/ai-catalog/{id}", aiCatalogH.Get)
	mux.HandleFunc("POST /{clientPrefix}/ai-catalog", aiCatalogH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/ai-catalog/{id}", aiCatalogH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/ai-catalog/{id}", aiCatalogH.Delete)

	// CrudDatabase routes.
	mux.HandleFunc("GET /{clientPrefix}/cruddatabase", crudDatabaseH.List)
	mux.HandleFunc("GET /{clientPrefix}/cruddatabase/{tenant}", crudDatabaseH.Get)
	mux.HandleFunc("POST /{clientPrefix}/cruddatabase", crudDatabaseH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/cruddatabase/{tenant}", crudDatabaseH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/cruddatabase/{tenant}", crudDatabaseH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/cruddatabase/test-connection", crudDatabaseH.TestConnection)
	mux.HandleFunc("GET /cruddatabase/classnames", crudDatabaseH.Classnames)

	// Sequence routes.
	mux.HandleFunc("GET /{clientPrefix}/sequences/{identifier}", sequenceH.Get)
	mux.HandleFunc("POST /{clientPrefix}/sequences/{identifier}/next", sequenceH.Next)
	mux.HandleFunc("PUT /{clientPrefix}/sequences/{identifier}", sequenceH.Reset)
	mux.HandleFunc("DELETE /{clientPrefix}/sequences/{identifier}", sequenceH.Delete)

	// Monitoring routes (read-only).
	mux.HandleFunc("GET /{clientPrefix}/monitoring", monitoringH.List)
	mux.HandleFunc("GET /{clientPrefix}/monitoring/{id}", monitoringH.Get)

	// Executor internal routes.
	mux.HandleFunc("GET /common/executor/pools", executorH.ListPools)
	mux.HandleFunc("GET /common/executor/registry", executorH.ListExecutors)
	mux.HandleFunc("POST /common/executor/register", executorH.Register)
	mux.HandleFunc("POST /common/executor/metrics", executorH.Metrics)
	mux.HandleFunc("GET /common/executor/pool/{clientPrefix}", executorH.GetTenantPool)
	mux.HandleFunc("PUT /common/executor/pool/{clientPrefix}", executorH.AssignTenantPool)

	// Client routes (read-only).
	mux.HandleFunc("GET /common/clients/{urlPrefix}", clientH.Get)
	mux.HandleFunc("GET /common/clients/{urlPrefix}/scheduling-eligible", clientH.SchedulingEligible)

	// Execution routes.
	mux.HandleFunc("POST /{clientPrefix}/{workflowName}", executionH.Execute)
	mux.HandleFunc("PUT /common/kill/{clientPrefix}/{id}", killH.Cancel)

	root := middleware.Chain(
		mux,
		middleware.Recovery(logger),
		middleware.Logger(logger),
		middleware.TenantResolution(),
		middleware.Auth(authProvider),
	)

	// Start background workers — they run for the lifetime of the test server.
	workerCtx, workerCancel := context.WithCancel(ctx)
	t.Cleanup(workerCancel)

	dispatcher := queue.NewDispatcher(
		queueRepo, workflowRepo, parameterRepo, chainRunner, monFactory, dashFactory, cancelRegistry,
		time.Second, defaultSchema, logger,
	)
	dispatcher.SetObservability(metricsRec, tracingProvider)
	go dispatcher.Run(workerCtx)

	sched := scheduler.New(scheduleRepo, clientRepo, queueRepo, defaultSchema, logger)
	go sched.Run(workerCtx)

	return httptest.NewServer(root)
}

// ---- helpers ----------------------------------------------------------------

func doJSON(t *testing.T, client *http.Client, method, url string, body any) *http.Response {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	require.NoError(t, err)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	require.NoError(t, err)
	return resp
}

func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return b
}

func unmarshalJSON(t *testing.T, b []byte, dst any) {
	t.Helper()
	require.NoError(t, json.Unmarshal(b, dst))
}

// uniqueName returns a name that is unique per test run to avoid conflicts
// between parallel test runs on a shared DB.
func uniqueName(prefix string) string {
	return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
}

// ---- Health -----------------------------------------------------------------

func TestHealth(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/health")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var result map[string]string
	unmarshalJSON(t, readBody(t, resp), &result)
	assert.Equal(t, "ok", result["status"])
}

// ---- Workflow CRUD ----------------------------------------------------------

func TestWorkflowCRUD(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	name := uniqueName("wf")
	base := fmt.Sprintf("%s/%s/workflows", srv.URL, prefix)

	// ---- Create ----------------------------------------------------------------
	createBody := map[string]any{
		"workflowname":        name,
		"clientprefix":        prefix,
		"integrationtype":     "REST",
		"active":              "S",
		"workflowdescription": "e2e test workflow",
		"starteraction":       json.RawMessage(`{"actionType":"RestStarterAction","actionName":"start"}`),
	}

	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create: %s", body)

	var created map[string]any
	unmarshalJSON(t, body, &created)
	assert.Equal(t, name, created["workflowname"])

	// ---- Get staging -----------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get: %s", body)

	var got map[string]any
	unmarshalJSON(t, body, &got)
	assert.Equal(t, name, got["workflowname"])
	assert.Equal(t, "e2e test workflow", got["workflowdescription"])

	// ---- List ------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list: %s", body)

	var list []map[string]any
	unmarshalJSON(t, body, &list)
	found := false
	for _, wf := range list {
		if wf["workflowname"] == name {
			found = true
			break
		}
	}
	assert.True(t, found, "created workflow must appear in the list")

	// ---- Save (update) ---------------------------------------------------------
	saveBody := map[string]any{
		"workflowname":        name,
		"clientprefix":        prefix,
		"integrationtype":     "REST",
		"active":              "S",
		"workflowdescription": "e2e updated description",
		"starteraction":       json.RawMessage(`{"actionType":"RestStarterAction","actionName":"start"}`),
	}
	resp = doJSON(t, client, http.MethodPut, base+"/"+name, saveBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "save: %s", body)

	// Verify description changed.
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var updated map[string]any
	unmarshalJSON(t, body, &updated)
	assert.Equal(t, "e2e updated description", updated["workflowdescription"])

	// ---- Apply to main ---------------------------------------------------------
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/workflows/apply/%s", srv.URL, prefix, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "apply: %s", body)

	// ---- Diff (staging vs body) ------------------------------------------------
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/workflows/diff/%s", srv.URL, prefix, name), saveBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "diff: %s", body)

	var diff map[string]string
	unmarshalJSON(t, body, &diff)
	assert.NotEmpty(t, diff["bodyHash"])
	assert.NotEmpty(t, diff["stagingHash"])

	// ---- MainDiff (staging vs main — should be unchanged after apply) ----------
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/workflows/mainDiff/%s", srv.URL, prefix, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "mainDiff: %s", body)

	var mainDiff map[string]string
	unmarshalJSON(t, body, &mainDiff)
	assert.Equal(t, "false", mainDiff["changed"], "staging and main should match after apply")

	// ---- Delete ----------------------------------------------------------------
	resp = doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, "delete: %s", body)

	// Verify gone.
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "should be 404 after delete")
}

// TestWorkflowDuplicateCreate verifies that creating the same workflow twice returns 409.
func TestWorkflowDuplicateCreate(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	name := uniqueName("dup")
	base := fmt.Sprintf("%s/%s/workflows", srv.URL, prefix)

	createBody := map[string]any{
		"workflowname":    name,
		"clientprefix":    prefix,
		"integrationtype": "REST",
		"active":          "S",
		"starteraction":   json.RawMessage(`{"actionType":"RestStarterAction","actionName":"start"}`),
	}

	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "first create: %s", body)

	// Second create — must conflict.
	resp = doJSON(t, client, http.MethodPost, base, createBody)
	body = readBody(t, resp)
	assert.Equal(t, http.StatusConflict, resp.StatusCode, "second create should be 409: %s", body)

	// Cleanup.
	doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
}

// TestWorkflowCompile verifies that compile returns 200 for a valid action tree
// and 400 for a critically invalid one.
func TestWorkflowCompile(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	compileURL := fmt.Sprintf("%s/%s/workflows/compile", srv.URL, prefix)

	// Valid minimal starter action — should compile OK (no CRITICAL).
	validBody := map[string]any{
		"starteraction": json.RawMessage(`{"actionType":"RestStarterAction","actionName":"start"}`),
	}
	resp := doJSON(t, client, http.MethodPost, compileURL, validBody)
	body := readBody(t, resp)
	assert.Equal(t, http.StatusOK, resp.StatusCode, "valid compile: %s", body)

	// Invalid action: empty actionType — compile should return CRITICAL and HTTP 400.
	invalidBody := map[string]any{
		"starteraction": json.RawMessage(`{"actionType":"","actionName":"start"}`),
	}
	resp = doJSON(t, client, http.MethodPost, compileURL, invalidBody)
	body = readBody(t, resp)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "invalid compile: %s", body)
}

// ---- Workflow Historic (list, read, rollback) --------------------------------

func TestWorkflowHistoric(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	name := uniqueName("hist")
	base := fmt.Sprintf("%s/%s/workflows", srv.URL, prefix)

	// Create and apply to generate a historic record.
	createBody := map[string]any{
		"workflowname":        name,
		"clientprefix":        prefix,
		"integrationtype":     "REST",
		"active":              "S",
		"workflowdescription": "version 1",
		"starteraction":       json.RawMessage(`{"actionType":"RestStarterAction","actionName":"start"}`),
	}
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create: %s", body)

	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/workflows/apply/%s", srv.URL, prefix, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "apply: %s", body)

	// ---- ListHistoric ----------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet,
		fmt.Sprintf("%s/%s/workflows/historic/%s", srv.URL, prefix, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list historic: %s", body)

	var versions []map[string]any
	unmarshalJSON(t, body, &versions)
	require.NotEmpty(t, versions, "must have at least one historic version after apply")

	// Get the version ID (comes back as a string).
	versionID := fmt.Sprintf("%v", versions[0]["id"])
	require.NotEmpty(t, versionID)

	// ---- ReadHistoric ----------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet,
		fmt.Sprintf("%s/%s/workflows/historic/read/%s", srv.URL, prefix, versionID), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "read historic: %s", body)

	var historicDef map[string]any
	unmarshalJSON(t, body, &historicDef)
	assert.Equal(t, name, historicDef["workflowname"])

	// ---- Update staging, then rollback to the historic version -----------------
	saveBody := map[string]any{
		"workflowname":        name,
		"clientprefix":        prefix,
		"integrationtype":     "REST",
		"active":              "S",
		"workflowdescription": "version 2 - modified",
		"starteraction":       json.RawMessage(`{"actionType":"RestStarterAction","actionName":"start"}`),
	}
	resp = doJSON(t, client, http.MethodPut, base+"/"+name, saveBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "save v2: %s", body)

	// Rollback staging to the historic version.
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/workflows/historic/rollback/%s/%s", srv.URL, prefix, name, versionID), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "rollback: %s", body)

	var rollbackResult map[string]string
	unmarshalJSON(t, body, &rollbackResult)
	assert.Equal(t, "rolled back", rollbackResult["status"])

	// Verify staging is back to version 1.
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var rolledBack map[string]any
	unmarshalJSON(t, body, &rolledBack)
	assert.Equal(t, "version 1", rolledBack["workflowdescription"], "staging should be rolled back to version 1")

	// Cleanup.
	doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
}

// ---- Credential CRUD --------------------------------------------------------

func TestCredentialCRUD(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	name := uniqueName("cred")
	base := fmt.Sprintf("%s/%s/credentials", srv.URL, prefix)

	// ---- Create ----------------------------------------------------------------
	createBody := map[string]any{
		"credentialName": name,
		"clientPrefix":   prefix,
		"type":           "BASIC",
		"username":       "testuser",
		"password":       "testpass",
	}
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create credential: %s", body)

	var created map[string]any
	unmarshalJSON(t, body, &created)
	assert.Equal(t, name, created["credentialName"])

	// ---- Get -------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get credential: %s", body)

	// ---- List ------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list credentials: %s", body)

	var list []map[string]any
	unmarshalJSON(t, body, &list)
	found := false
	for _, c := range list {
		if c["credentialName"] == name {
			found = true
			break
		}
	}
	assert.True(t, found, "created credential must appear in list")

	// ---- Update ----------------------------------------------------------------
	updateBody := map[string]any{
		"credentialName": name,
		"clientPrefix":   prefix,
		"type":           "BASIC",
		"username":       "updateduser",
		"password":       "updatedpass",
	}
	resp = doJSON(t, client, http.MethodPut, base+"/"+name, updateBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "update credential: %s", body)

	// ---- Delete ----------------------------------------------------------------
	resp = doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, "delete credential: %s", body)

	// Verify gone.
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "should be 404 after delete")
}

// ---- Parameter CRUD ---------------------------------------------------------

func TestParameterCRUD(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	name := uniqueName("param")
	base := fmt.Sprintf("%s/%s/parameters", srv.URL, prefix)

	// ---- Create ----------------------------------------------------------------
	createBody := map[string]any{
		"parameterName":        name,
		"parameterValue":       "test-value",
		"parameterDescription": "e2e test parameter",
		"clientPrefix":         prefix,
	}
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create parameter: %s", body)

	// ---- Get -------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get parameter: %s", body)

	// ---- List ------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list parameters: %s", body)

	var list []map[string]any
	unmarshalJSON(t, body, &list)
	found := false
	for _, p := range list {
		if p["parameterName"] == name {
			found = true
			break
		}
	}
	assert.True(t, found, "created parameter must appear in list")

	// ---- Update ----------------------------------------------------------------
	updateBody := map[string]any{
		"parameterName":        name,
		"parameterValue":       "updated-value",
		"parameterDescription": "updated description",
		"clientPrefix":         prefix,
	}
	resp = doJSON(t, client, http.MethodPut, base+"/"+name, updateBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "update parameter: %s", body)

	// ---- Delete ----------------------------------------------------------------
	resp = doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, "delete parameter: %s", body)
}

// ---- FromTo CRUD ------------------------------------------------------------

func TestFromToCRUD(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	collection := uniqueName("col")
	fromVal := "sourceA"
	fromB64 := base64.StdEncoding.EncodeToString([]byte(fromVal))
	base := fmt.Sprintf("%s/%s/fromto", srv.URL, prefix)

	// ---- Create ----------------------------------------------------------------
	createBody := map[string]any{
		"collection":   collection,
		"from":         fromVal,
		"to":           "destinationB",
		"clientPrefix": prefix,
	}
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create fromto: %s", body)

	// ---- Get -------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet,
		fmt.Sprintf("%s/%s/%s", base, collection, fromB64), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get fromto: %s", body)

	var got map[string]any
	unmarshalJSON(t, body, &got)
	assert.Equal(t, "destinationB", got["to"])

	// ---- List by collection ----------------------------------------------------
	resp = doJSON(t, client, http.MethodGet,
		fmt.Sprintf("%s/%s", base, collection), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list fromto: %s", body)

	var listResult []map[string]any
	unmarshalJSON(t, body, &listResult)
	assert.NotEmpty(t, listResult)

	// ---- Update ----------------------------------------------------------------
	updateBody := map[string]any{
		"collection":   collection,
		"from":         fromVal,
		"to":           "updatedDestination",
		"clientPrefix": prefix,
	}
	resp = doJSON(t, client, http.MethodPut,
		fmt.Sprintf("%s/%s/%s", base, collection, fromB64), updateBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "update fromto: %s", body)

	// ---- Delete ----------------------------------------------------------------
	resp = doJSON(t, client, http.MethodDelete,
		fmt.Sprintf("%s/%s/%s", base, collection, fromB64), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, "delete fromto: %s", body)

	// Verify gone.
	resp = doJSON(t, client, http.MethodGet,
		fmt.Sprintf("%s/%s/%s", base, collection, fromB64), nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "should be 404 after delete")
}

// ---- AI Catalog CRUD --------------------------------------------------------

func TestAICatalogCRUD(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	base := fmt.Sprintf("%s/%s/ai-catalog", srv.URL, prefix)

	// ---- Create ----------------------------------------------------------------
	createBody := map[string]any{
		"name":         uniqueName("ai"),
		"provider":     "openai",
		"model":        "gpt-4",
		"prompt":       "You are a helpful assistant.",
		"clientPrefix": prefix,
	}
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create ai-catalog: %s", body)

	var created map[string]any
	unmarshalJSON(t, body, &created)
	// The ID should be returned (as a number or string).
	id := fmt.Sprintf("%v", created["id"])
	require.NotEmpty(t, id)

	// ---- Get -------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base+"/"+id, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get ai-catalog: %s", body)

	// ---- List ------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list ai-catalog: %s", body)

	// ---- Update ----------------------------------------------------------------
	updateBody := map[string]any{
		"name":         createBody["name"],
		"provider":     "anthropic",
		"model":        "claude-4",
		"prompt":       "Updated prompt.",
		"clientPrefix": prefix,
	}
	resp = doJSON(t, client, http.MethodPut, base+"/"+id, updateBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "update ai-catalog: %s", body)

	// ---- Delete ----------------------------------------------------------------
	resp = doJSON(t, client, http.MethodDelete, base+"/"+id, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, "delete ai-catalog: %s", body)
}

// ---- Sequence CRUD ----------------------------------------------------------

func TestSequenceCRUD(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	identifier := uniqueName("seq")
	base := fmt.Sprintf("%s/%s/sequences", srv.URL, prefix)

	// ---- Next (auto-creates at 1) ----------------------------------------------
	resp := doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/next", base, identifier), nil)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "next: %s", body)

	var nextResult map[string]any
	unmarshalJSON(t, body, &nextResult)
	assert.Equal(t, float64(1), nextResult["value"], "first next should be 1")

	// ---- Next again (should be 2) ----------------------------------------------
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/next", base, identifier), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "next 2: %s", body)

	unmarshalJSON(t, body, &nextResult)
	assert.Equal(t, float64(2), nextResult["value"], "second next should be 2")

	// ---- Get -------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet,
		fmt.Sprintf("%s/%s", base, identifier), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get sequence: %s", body)

	// ---- Reset to 100 ----------------------------------------------------------
	resp = doJSON(t, client, http.MethodPut,
		fmt.Sprintf("%s/%s", base, identifier),
		map[string]any{"value": 100})
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "reset: %s", body)

	var resetResult map[string]any
	unmarshalJSON(t, body, &resetResult)
	assert.Equal(t, float64(100), resetResult["value"], "reset value should be 100")

	// ---- Next after reset (should be 101) --------------------------------------
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/next", base, identifier), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "next after reset: %s", body)

	unmarshalJSON(t, body, &nextResult)
	assert.Equal(t, float64(101), nextResult["value"], "next after reset to 100 should be 101")

	// ---- Delete ----------------------------------------------------------------
	resp = doJSON(t, client, http.MethodDelete,
		fmt.Sprintf("%s/%s", base, identifier), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, "delete sequence: %s", body)

	// Verify gone — Get should 404.
	resp = doJSON(t, client, http.MethodGet,
		fmt.Sprintf("%s/%s", base, identifier), nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "should be 404 after delete")
}

// ---- Monitoring (read-only) -------------------------------------------------

func TestMonitoringReadOnly(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"

	// List monitoring — should return 200 even if empty.
	resp := doJSON(t, client, http.MethodGet,
		fmt.Sprintf("%s/%s/monitoring", srv.URL, prefix), nil)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list monitoring: %s", body)

	// Get non-existent monitoring record — should 404.
	resp = doJSON(t, client, http.MethodGet,
		fmt.Sprintf("%s/%s/monitoring/nonexistent-id", srv.URL, prefix), nil)
	// Accept either 404 or 500 (bad ID format), depending on implementation.
	assert.True(t, resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusInternalServerError,
		"get non-existent monitoring: expected 404 or 500, got %d", resp.StatusCode)
	readBody(t, resp) // drain body
}

// ---- Executor Registry (platform-wide) --------------------------------------

func TestExecutorRegistry(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()

	// ---- ListPools (empty initially) -------------------------------------------
	resp := doJSON(t, client, http.MethodGet, srv.URL+"/common/executor/pools", nil)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list pools: %s", body)

	// ---- ListExecutors (empty initially) ---------------------------------------
	resp = doJSON(t, client, http.MethodGet, srv.URL+"/common/executor/registry", nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list executors: %s", body)

	// ---- Register an executor --------------------------------------------------
	regBody := map[string]any{
		"address":  "localhost:50051",
		"poolName": "community",
	}
	resp = doJSON(t, client, http.MethodPost, srv.URL+"/common/executor/register", regBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "register executor: %s", body)

	// ---- ListExecutors again — should have one now -----------------------------
	resp = doJSON(t, client, http.MethodGet, srv.URL+"/common/executor/registry", nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list executors after register: %s", body)

	// ---- AssignTenantPool ------------------------------------------------------
	resp = doJSON(t, client, http.MethodPut,
		srv.URL+"/common/executor/pool/e2etest",
		map[string]any{"poolName": "community"})
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "assign tenant pool: %s", body)

	// ---- GetTenantPool ---------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, srv.URL+"/common/executor/pool/e2etest", nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get tenant pool: %s", body)

	// ---- Post metrics ----------------------------------------------------------
	metricsBody := map[string]any{
		"Address":          "localhost:50051",
		"PoolName":         "community",
		"Status":           "HEALTHY",
		"CPUPercent":       45.2,
		"MemoryUsedBytes":  int64(536870912),
		"MemoryLimitBytes": int64(1073741824),
		"JVMHeapUsed":      int64(268435456),
		"JVMHeapMax":       int64(536870912),
		"ThreadCount":      42,
	}
	resp = doJSON(t, client, http.MethodPost, srv.URL+"/common/executor/metrics", metricsBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "post metrics: %s", body)
}

// ---- Client endpoints (platform-wide, read-only) ----------------------------

func TestClientEndpoints(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()

	// Get non-existent client — should 404.
	resp := doJSON(t, client, http.MethodGet,
		srv.URL+"/common/clients/nonexistent", nil)
	body := readBody(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "get non-existent client: %s", body)

	// Scheduling eligible for non-existent client — should 404.
	resp = doJSON(t, client, http.MethodGet,
		srv.URL+"/common/clients/nonexistent/scheduling-eligible", nil)
	body = readBody(t, resp)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "scheduling-eligible non-existent: %s", body)
}

// ---- CrudDatabase CRUD -----------------------------------------------------

func TestCrudDatabaseCRUD(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	tenant := uniqueName("dbcfg")
	base := fmt.Sprintf("%s/%s/cruddatabase", srv.URL, prefix)

	// First create a credential that the DB config references.
	credName := uniqueName("dbcred")
	credBase := fmt.Sprintf("%s/%s/credentials", srv.URL, prefix)
	credBody := map[string]any{
		"credentialName": credName,
		"clientPrefix":   prefix,
		"type":           "BASIC",
		"username":       "dbuser",
		"password":       "dbpass",
	}
	resp := doJSON(t, client, http.MethodPost, credBase, credBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create credential for db config: %s", body)

	// ---- Create ----------------------------------------------------------------
	createBody := map[string]any{
		"tenant":         tenant,
		"clientPrefix":   prefix,
		"classname":      "Postgres",
		"urlConnection":  "postgres://localhost:5432/testdb?sslmode=disable",
		"credentialName": credName,
		"active":         "S",
	}
	resp = doJSON(t, client, http.MethodPost, base, createBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create db config: %s", body)

	var created map[string]any
	unmarshalJSON(t, body, &created)
	assert.Equal(t, tenant, created["tenant"])
	assert.Equal(t, "", created["urlConnection"], "urlConnection should be blanked in response")

	// ---- Duplicate create should 409 -------------------------------------------
	resp = doJSON(t, client, http.MethodPost, base, createBody)
	body = readBody(t, resp)
	assert.Equal(t, http.StatusConflict, resp.StatusCode, "duplicate create should be 409: %s", body)

	// ---- Get -------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base+"/"+tenant, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get db config: %s", body)

	var got map[string]any
	unmarshalJSON(t, body, &got)
	assert.Equal(t, tenant, got["tenant"])
	assert.Equal(t, "Postgres", got["classname"])
	assert.Equal(t, "", got["urlConnection"], "urlConnection should be blanked in API response")

	// ---- List ------------------------------------------------------------------
	resp = doJSON(t, client, http.MethodGet, base, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "list db configs: %s", body)

	var list []map[string]any
	unmarshalJSON(t, body, &list)
	found := false
	for _, cfg := range list {
		if cfg["tenant"] == tenant {
			found = true
			break
		}
	}
	assert.True(t, found, "created db config must appear in list")

	// ---- Update ----------------------------------------------------------------
	updateBody := map[string]any{
		"tenant":         tenant,
		"clientPrefix":   prefix,
		"classname":      "PostgresSSL",
		"urlConnection":  "postgres://localhost:5432/testdb?sslmode=require",
		"credentialName": credName,
		"active":         "S",
	}
	resp = doJSON(t, client, http.MethodPut, base+"/"+tenant, updateBody)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "update db config: %s", body)

	// Verify classname changed.
	resp = doJSON(t, client, http.MethodGet, base+"/"+tenant, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var updated map[string]any
	unmarshalJSON(t, body, &updated)
	assert.Equal(t, "PostgresSSL", updated["classname"])

	// ---- Delete ----------------------------------------------------------------
	resp = doJSON(t, client, http.MethodDelete, base+"/"+tenant, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode, "delete db config: %s", body)

	// Verify gone.
	resp = doJSON(t, client, http.MethodGet, base+"/"+tenant, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "should be 404 after delete")

	// Cleanup credential.
	doJSON(t, client, http.MethodDelete, credBase+"/"+credName, nil)
}

// TestCrudDatabaseClassnames verifies the classnames endpoint returns all supported drivers.
func TestCrudDatabaseClassnames(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	resp, err := srv.Client().Get(srv.URL + "/cruddatabase/classnames")
	require.NoError(t, err)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "classnames: %s", body)

	var classnames []string
	unmarshalJSON(t, body, &classnames)
	assert.Contains(t, classnames, "Postgres")
	assert.Contains(t, classnames, "PostgresSSL")
	assert.Contains(t, classnames, "MySql")
	assert.Contains(t, classnames, "SQLServer")
	assert.Contains(t, classnames, "Oracle")
	assert.Len(t, classnames, 5, "should have exactly 5 driver classnames")
}

// ---- Export/Import: Workflows -----------------------------------------------

func TestWorkflowExportImport(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	name := uniqueName("expwf")
	base := fmt.Sprintf("%s/%s/workflows", srv.URL, prefix)

	// Create a workflow to export.
	createBody := map[string]any{
		"workflowname":        name,
		"clientprefix":        prefix,
		"integrationtype":     "REST",
		"active":              "S",
		"workflowdescription": "export test workflow",
		"starteraction":       json.RawMessage(`{"actionType":"RestStarterAction","actionName":"start"}`),
	}
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create: %s", body)

	// ---- Export single item ----------------------------------------------------
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/export-item/%s", base, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "export-item: %s", body)

	var exportResult map[string]string
	unmarshalJSON(t, body, &exportResult)
	blob := exportResult["data"]
	require.NotEmpty(t, blob, "export blob must not be empty")

	// ---- Export all -------------------------------------------------------------
	resp = doJSON(t, client, http.MethodPost, base+"/export-all", nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "export-all: %s", body)

	var exportAllResult map[string]string
	unmarshalJSON(t, body, &exportAllResult)
	assert.NotEmpty(t, exportAllResult["data"])

	// ---- Delete the original, then import it back -----------------------------
	resp = doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
	readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Verify deleted.
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	readBody(t, resp)

	// Import the exported blob.
	resp = doJSON(t, client, http.MethodPost, base+"/import-all",
		map[string]string{"data": blob})
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "import-all: %s", body)

	var importResult map[string]any
	unmarshalJSON(t, body, &importResult)
	assert.Equal(t, float64(1), importResult["imported"])

	// Verify restored.
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get after import: %s", body)

	var restored map[string]any
	unmarshalJSON(t, body, &restored)
	assert.Equal(t, name, restored["workflowname"])
	assert.Equal(t, "export test workflow", restored["workflowdescription"])

	// ---- Import again (upsert — should update, not conflict) -------------------
	resp = doJSON(t, client, http.MethodPost, base+"/import-all",
		map[string]string{"data": blob})
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "import-all upsert: %s", body)

	// Cleanup.
	doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
}

// ---- Export/Import: Credentials ---------------------------------------------

func TestCredentialExportImport(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	name := uniqueName("expcred")
	base := fmt.Sprintf("%s/%s/credentials", srv.URL, prefix)

	// Create a credential to export.
	createBody := map[string]any{
		"credentialName": name,
		"clientPrefix":   prefix,
		"type":           "BASIC",
		"username":       "exportuser",
		"password":       "exportpass",
	}
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create credential: %s", body)

	// ---- Export single item ----------------------------------------------------
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/export-item/%s", base, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "export-item: %s", body)

	var exportResult map[string]string
	unmarshalJSON(t, body, &exportResult)
	blob := exportResult["data"]
	require.NotEmpty(t, blob)

	// ---- Export all -------------------------------------------------------------
	resp = doJSON(t, client, http.MethodPost, base+"/export-all", nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "export-all: %s", body)

	// ---- Delete, then import ---------------------------------------------------
	resp = doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
	readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	resp = doJSON(t, client, http.MethodPost, base+"/import-all",
		map[string]string{"data": blob})
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "import-all: %s", body)

	var importResult map[string]any
	unmarshalJSON(t, body, &importResult)
	assert.Equal(t, float64(1), importResult["imported"])

	// Verify restored.
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get after import: %s", body)

	var restored map[string]any
	unmarshalJSON(t, body, &restored)
	assert.Equal(t, name, restored["credentialName"])
	assert.Equal(t, "exportuser", restored["username"])

	// ---- Upsert import (should succeed, not conflict) --------------------------
	resp = doJSON(t, client, http.MethodPost, base+"/import-all",
		map[string]string{"data": blob})
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "import-all upsert: %s", body)

	// Cleanup.
	doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
}

// ---- newTestServerWithActions -----------------------------------------------
// Like newTestServer but also registers all native Go action implementations so
// workflows that use FinalizeExecutionAction and other stateless actions can run
// to completion without a Java executor.
func newTestServerWithActions(t *testing.T, dsn string) (*httptest.Server, *pgxpool.Pool) {
	t.Helper()

	require.NoError(t, db.RunMigrations(migrations.FS, ".", dsn), "migrations must apply cleanly")

	ctx := context.Background()
	pool, err := db.NewPool(ctx, dsn)
	require.NoError(t, err, "db pool")
	t.Cleanup(pool.Close)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	emitter := events.New("http://127.0.0.1:0", logger)

	const defaultSchema = "public"
	const cryptoPasswd = "test-crypto-passwd-32-bytes-long!!"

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

	monFactory := monitoring.NewFactory(pool)
	dashFactory := dashboard.NewFactory(pool)

	cancelRegistry := executor.NewCancelRegistry()
	nativeActions := executor.NewActionRegistry()
	actions.RegisterAll(nativeActions) // register stateless native actions

	bridge := executor.NewJavaBridgeClient(executorRepo, monFactory, logger)
	chainRunner := executor.NewChainRunner(bridge, monFactory.ForSchema(defaultSchema), cancelRegistry, nativeActions)

	metricsRec := metrics.New(false)
	tracingProvider, _ := tracing.Init(ctx, "gohnnect-test", "")
	chainRunner.SetObservability(metricsRec, tracingProvider)
	bridge.SetObservability(metricsRec, tracingProvider)
	t.Cleanup(bridge.Close)

	workflowSvc := service.NewWorkflowService(workflowRepo, scheduleRepo, emitter, false, defaultSchema, logger)
	credentialSvc := service.NewCredentialService(credentialRepo, emitter, cryptoPasswd, defaultSchema, logger)
	parameterSvc := service.NewParameterService(parameterRepo, emitter, cryptoPasswd, defaultSchema, logger)
	fromtoSvc := service.NewFromToService(fromtoRepo, emitter, defaultSchema, logger)
	sequenceSvc := service.NewSequenceService(sequenceRepo, defaultSchema, logger)
	aiCatalogSvc := service.NewAICatalogService(aiCatalogRepo, emitter, defaultSchema, logger)
	crudDatabaseSvc := service.NewCrudDatabaseService(crudDatabaseRepo, credentialRepo, emitter, cryptoPasswd, defaultSchema, logger)
	exportImportSvc := service.NewExportImportService(workflowRepo, credentialRepo, parameterRepo, cryptoPasswd, defaultSchema, logger)

	workflowH := handler.NewWorkflow(workflowSvc, versionStore)
	credentialH := handler.NewCredential(credentialSvc)
	parameterH := handler.NewParameter(parameterSvc)
	fromtoH := handler.NewFromTo(fromtoSvc)
	aiCatalogH := handler.NewAICatalog(aiCatalogSvc)
	sequenceH := handler.NewSequence(sequenceSvc)
	monitoringH := handler.NewMonitoring(monitoringRepo, defaultSchema)
	executorH := handler.NewExecutor(executorRepo, "public")
	clientH := handler.NewClient(clientRepo, defaultSchema)
	executionH := handler.NewExecution(workflowRepo, parameterRepo, chainRunner, monFactory, dashFactory, cancelRegistry, defaultSchema, logger)
	executionH.SetObservability(metricsRec, tracingProvider)
	killH := handler.NewKill(cancelRegistry)
	crudDatabaseH := handler.NewCrudDatabase(crudDatabaseSvc)
	exportImportH := handler.NewExportImport(exportImportSvc)

	authProvider := middleware.NewStaticKeyAuthProvider("", logger)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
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
	mux.HandleFunc("GET /{clientPrefix}/credentials", credentialH.List)
	mux.HandleFunc("GET /{clientPrefix}/credentials/{name}", credentialH.Get)
	mux.HandleFunc("POST /{clientPrefix}/credentials", credentialH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/credentials/{name}", credentialH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/credentials/{name}", credentialH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/credentials/export-item/{credentialName}", exportImportH.ExportCredentialItem)
	mux.HandleFunc("POST /{clientPrefix}/credentials/export-all", exportImportH.ExportCredentialAll)
	mux.HandleFunc("POST /{clientPrefix}/credentials/import-all", exportImportH.ImportCredentialAll)
	mux.HandleFunc("GET /{clientPrefix}/parameters", parameterH.List)
	mux.HandleFunc("GET /{clientPrefix}/parameters/{name}", parameterH.Get)
	mux.HandleFunc("POST /{clientPrefix}/parameters", parameterH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/parameters/{name}", parameterH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/parameters/{name}", parameterH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/parameters/export-item/{parameterName}", exportImportH.ExportParameterItem)
	mux.HandleFunc("POST /{clientPrefix}/parameters/export-all", exportImportH.ExportParameterAll)
	mux.HandleFunc("POST /{clientPrefix}/parameters/import-all", exportImportH.ImportParameterAll)
	mux.HandleFunc("GET /{clientPrefix}/fromto/{collection}", fromtoH.List)
	mux.HandleFunc("GET /{clientPrefix}/fromto/{collection}/{from}", fromtoH.Get)
	mux.HandleFunc("POST /{clientPrefix}/fromto", fromtoH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/fromto/{collection}/{from}", fromtoH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/fromto/{collection}/{from}", fromtoH.Delete)
	mux.HandleFunc("GET /{clientPrefix}/ai-catalog", aiCatalogH.List)
	mux.HandleFunc("GET /{clientPrefix}/ai-catalog/{id}", aiCatalogH.Get)
	mux.HandleFunc("POST /{clientPrefix}/ai-catalog", aiCatalogH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/ai-catalog/{id}", aiCatalogH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/ai-catalog/{id}", aiCatalogH.Delete)
	mux.HandleFunc("GET /{clientPrefix}/cruddatabase", crudDatabaseH.List)
	mux.HandleFunc("GET /{clientPrefix}/cruddatabase/{tenant}", crudDatabaseH.Get)
	mux.HandleFunc("POST /{clientPrefix}/cruddatabase", crudDatabaseH.Create)
	mux.HandleFunc("PUT /{clientPrefix}/cruddatabase/{tenant}", crudDatabaseH.Update)
	mux.HandleFunc("DELETE /{clientPrefix}/cruddatabase/{tenant}", crudDatabaseH.Delete)
	mux.HandleFunc("POST /{clientPrefix}/cruddatabase/test-connection", crudDatabaseH.TestConnection)
	mux.HandleFunc("GET /cruddatabase/classnames", crudDatabaseH.Classnames)
	mux.HandleFunc("GET /{clientPrefix}/sequences/{identifier}", sequenceH.Get)
	mux.HandleFunc("POST /{clientPrefix}/sequences/{identifier}/next", sequenceH.Next)
	mux.HandleFunc("PUT /{clientPrefix}/sequences/{identifier}", sequenceH.Reset)
	mux.HandleFunc("DELETE /{clientPrefix}/sequences/{identifier}", sequenceH.Delete)
	mux.HandleFunc("GET /{clientPrefix}/monitoring", monitoringH.List)
	mux.HandleFunc("GET /{clientPrefix}/monitoring/{id}", monitoringH.Get)
	mux.HandleFunc("GET /common/executor/pools", executorH.ListPools)
	mux.HandleFunc("GET /common/executor/registry", executorH.ListExecutors)
	mux.HandleFunc("POST /common/executor/register", executorH.Register)
	mux.HandleFunc("POST /common/executor/metrics", executorH.Metrics)
	mux.HandleFunc("GET /common/executor/pool/{clientPrefix}", executorH.GetTenantPool)
	mux.HandleFunc("PUT /common/executor/pool/{clientPrefix}", executorH.AssignTenantPool)
	mux.HandleFunc("GET /common/clients/{urlPrefix}", clientH.Get)
	mux.HandleFunc("GET /common/clients/{urlPrefix}/scheduling-eligible", clientH.SchedulingEligible)
	mux.HandleFunc("POST /{clientPrefix}/{workflowName}", executionH.Execute)
	mux.HandleFunc("PUT /common/kill/{clientPrefix}/{id}", killH.Cancel)

	root := middleware.Chain(
		mux,
		middleware.Recovery(logger),
		middleware.Logger(logger),
		middleware.TenantResolution(),
		middleware.Auth(authProvider),
	)

	workerCtx, workerCancel := context.WithCancel(ctx)
	t.Cleanup(workerCancel)

	dispatcher := queue.NewDispatcher(
		queueRepo, workflowRepo, parameterRepo, chainRunner, monFactory, dashFactory, cancelRegistry,
		200*time.Millisecond, defaultSchema, logger,
	)
	dispatcher.SetObservability(metricsRec, tracingProvider)
	go dispatcher.Run(workerCtx)

	sched := scheduler.New(scheduleRepo, clientRepo, queueRepo, defaultSchema, logger)
	go sched.Run(workerCtx)

	return httptest.NewServer(root), pool
}

// ---- Workflow REST Execution ------------------------------------------------

// TestWorkflowRESTExecution creates a REST workflow using only native Go actions
// (FinalizeExecutionAction), applies it to main, then POSTs to the execution
// endpoint. Verifies the response and that a monitoring_process record was created.
func TestWorkflowRESTExecution(t *testing.T) {
	dsn := testDSN(t)
	srv, pool := newTestServerWithActions(t, dsn)
	defer srv.Close()

	ctx := context.Background()
	client := srv.Client()
	prefix := uniqueName("exec")
	name := uniqueName("execwf")
	base := fmt.Sprintf("%s/%s/workflows", srv.URL, prefix)

	// A workflow that immediately finalizes (returns nil via FinalizeExecutionAction).
	// FinalizeExecutionAction is a registered native action → no Java bridge needed.
	starterAction := json.RawMessage(`{
		"actionType": "br.com.senior.plutaoapp.workflow.actions.FinalizeExecutionAction",
		"actionName": "finalize",
		"objectName": ""
	}`)

	createBody := map[string]any{
		"workflowname":        name,
		"clientprefix":        prefix,
		"integrationtype":     "REST",
		"active":              "S",
		"workflowdescription": "e2e execution test",
		"starteraction":       starterAction,
	}

	// Create and apply.
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create workflow: %s", body)

	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/workflows/apply/%s", srv.URL, prefix, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "apply workflow: %s", body)

	// Execute the workflow.
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/%s", srv.URL, prefix, name), nil)
	body = readBody(t, resp)
	// FinalizeExecutionAction returns nil → handler writes 204.
	assert.Equal(t, http.StatusNoContent, resp.StatusCode, "execute workflow: %s", body)

	// Poll for the monitoring_process record (up to 3 seconds).
	integrationID := fmt.Sprintf("%s/%s", prefix, name)
	var monStatus string
	require.Eventually(t, func() bool {
		row := pool.QueryRow(ctx,
			`SELECT result_status FROM public.monitoring_process
			 WHERE integration_identifier = $1
			 ORDER BY start_date_time DESC LIMIT 1`,
			integrationID)
		return row.Scan(&monStatus) == nil
	}, 3*time.Second, 100*time.Millisecond, "monitoring_process record should appear")

	assert.Equal(t, "SUCCESS", monStatus, "execution should finish with SUCCESS status")

	// Cleanup.
	doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
}

// ---- JOB Scheduling and Dispatch -------------------------------------------

// TestJOBSchedulingAndDispatch creates a JOB workflow, applies it (which upserts a
// job_schedule row), then force-sets next_run_at to the past so the scheduler will
// claim it on its next tick, enqueues it, and waits for the dispatcher to run the
// workflow. Verifies a monitoring_process record is created.
func TestJOBSchedulingAndDispatch(t *testing.T) {
	dsn := testDSN(t)
	srv, pool := newTestServerWithActions(t, dsn)
	defer srv.Close()

	ctx := context.Background()
	client := srv.Client()
	prefix := uniqueName("job")
	name := uniqueName("jobwf")
	base := fmt.Sprintf("%s/%s/workflows", srv.URL, prefix)

	// Insert a client row so the scheduler considers this tenant eligible.
	cutDate := time.Now().Add(-24 * time.Hour).UTC()
	_, err := pool.Exec(ctx,
		`INSERT INTO public.client (url_prefix, active, platform, cut_date)
		 VALUES ($1,'S','S',$2)
		 ON CONFLICT (url_prefix) DO UPDATE SET active='S', platform='S', cut_date=$2`,
		prefix, cutDate,
	)
	require.NoError(t, err, "insert client row")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(),
			`DELETE FROM public.client WHERE url_prefix = $1`, prefix)
	})

	// JOB workflow with a native-only action (FinalizeExecutionAction).
	// cron_expression is embedded in the StarterAction; "0 0 1 1 *" = once a year.
	// We will manually force next_run_at to the past after apply.
	starterAction := json.RawMessage(`{
		"actionType": "br.com.senior.plutaoapp.workflow.actions.FinalizeExecutionAction",
		"actionName": "finalize",
		"objectName": "",
		"cronExpression": "0 0 1 1 *"
	}`)

	createBody := map[string]any{
		"workflowname":        name,
		"clientprefix":        prefix,
		"integrationtype":     "JOB",
		"active":              "S",
		"workflowdescription": "e2e JOB scheduling test",
		"starteraction":       starterAction,
	}

	// Create + apply (apply upserts job_schedule row).
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create JOB workflow: %s", body)

	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/workflows/apply/%s", srv.URL, prefix, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "apply JOB workflow: %s", body)

	// Verify job_schedule row was created.
	var schedActive bool
	err = pool.QueryRow(ctx,
		`SELECT active FROM public.job_schedule
		 WHERE client_prefix = $1 AND workflow_name = $2`,
		prefix, name).Scan(&schedActive)
	require.NoError(t, err, "job_schedule row must exist after apply")
	assert.True(t, schedActive, "job_schedule must be active after apply")

	// Force next_run_at into the past so the scheduler claims it on the next tick.
	past := time.Now().Add(-1 * time.Minute).UTC()
	_, err = pool.Exec(ctx,
		`UPDATE public.job_schedule SET next_run_at = $1
		 WHERE client_prefix = $2 AND workflow_name = $3`,
		past, prefix, name)
	require.NoError(t, err, "force next_run_at to past")

	// Wait for the scheduler to enqueue the item AND for the dispatcher to process it.
	// The scheduler ticks every 5s, but newTestServerWithActions sets dispatcher to 200ms.
	// We wait up to 12 seconds to cover at least two scheduler ticks.
	integrationID := fmt.Sprintf("%s/%s", prefix, name)
	var monStatus string
	require.Eventually(t, func() bool {
		row := pool.QueryRow(ctx,
			`SELECT result_status FROM public.monitoring_process
			 WHERE integration_identifier = $1 AND is_job = true
			 ORDER BY start_date_time DESC LIMIT 1`,
			integrationID)
		return row.Scan(&monStatus) == nil
	}, 15*time.Second, 200*time.Millisecond, "monitoring_process record for JOB should appear within 15s")

	assert.Equal(t, "SUCCESS", monStatus, "JOB execution should finish with SUCCESS status")

	// Cleanup.
	doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
}

// ---- Export/Import: Parameters ----------------------------------------------

func TestParameterExportImport(t *testing.T) {
	dsn := testDSN(t)
	srv := newTestServer(t, dsn)
	defer srv.Close()

	client := srv.Client()
	prefix := "e2etest"
	name := uniqueName("expparam")
	base := fmt.Sprintf("%s/%s/parameters", srv.URL, prefix)

	// Create a parameter to export.
	createBody := map[string]any{
		"parameterName":        name,
		"parameterValue":       "export-test-value",
		"parameterDescription": "export test parameter",
		"clientPrefix":         prefix,
	}
	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create parameter: %s", body)

	// ---- Export single item ----------------------------------------------------
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/export-item/%s", base, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "export-item: %s", body)

	var exportResult map[string]string
	unmarshalJSON(t, body, &exportResult)
	blob := exportResult["data"]
	require.NotEmpty(t, blob)

	// ---- Export all -------------------------------------------------------------
	resp = doJSON(t, client, http.MethodPost, base+"/export-all", nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "export-all: %s", body)

	// ---- Delete, then import ---------------------------------------------------
	resp = doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
	readBody(t, resp)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	resp = doJSON(t, client, http.MethodPost, base+"/import-all",
		map[string]string{"data": blob})
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "import-all: %s", body)

	var importResult map[string]any
	unmarshalJSON(t, body, &importResult)
	assert.Equal(t, float64(1), importResult["imported"])

	// Verify restored.
	resp = doJSON(t, client, http.MethodGet, base+"/"+name, nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "get after import: %s", body)

	var restored map[string]any
	unmarshalJSON(t, body, &restored)
	assert.Equal(t, name, restored["parameterName"])

	// ---- Upsert import (should succeed, not conflict) --------------------------
	resp = doJSON(t, client, http.MethodPost, base+"/import-all",
		map[string]string{"data": blob})
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "import-all upsert: %s", body)

	// Cleanup.
	doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
}

// ---- Failure Counting and Auto-Deactivation ---------------------------------

// TestFailureCountingAndDeactivation creates a REST workflow configured with
// maxfailuresbeforedeactivation=2 and a StarterAction that references an
// unregistered action type (will fail via the Java bridge with "no healthy
// executors"). The workflow is applied to main, then enqueued twice via the
// dispatcher. After two failures the workflow should be deactivated (active='N').
func TestFailureCountingAndDeactivation(t *testing.T) {
	dsn := testDSN(t)

	// Use the standard test server (no native actions) so the unregistered
	// action type falls through to the Java bridge and always fails.
	srv := newTestServer(t, dsn)
	defer srv.Close()

	// We also need direct DB access for verification and queue insertion.
	ctx := context.Background()
	pool, err := db.NewPool(ctx, dsn)
	require.NoError(t, err, "open verification pool")
	t.Cleanup(pool.Close)

	client := srv.Client()
	prefix := uniqueName("fail")
	name := uniqueName("failwf")
	base := fmt.Sprintf("%s/%s/workflows", srv.URL, prefix)

	// A workflow that always fails: uses an action type not registered natively
	// → falls through to Java bridge → fails with ActionError (no executors).
	createBody := map[string]any{
		"workflowname":                  name,
		"clientprefix":                  prefix,
		"integrationtype":               "REST",
		"active":                        "S",
		"workflowdescription":           "e2e failure counting test",
		"maxfailuresbeforedeactivation": 2,
		"starteraction": json.RawMessage(`{
			"actionType": "br.com.senior.plutaoapp.workflow.actions.SetValueExpressionAction",
			"actionName": "always-fails"
		}`),
	}

	resp := doJSON(t, client, http.MethodPost, base, createBody)
	body := readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "create workflow: %s", body)

	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/workflows/apply/%s", srv.URL, prefix, name), nil)
	body = readBody(t, resp)
	require.Equal(t, http.StatusOK, resp.StatusCode, "apply workflow: %s", body)

	// Enqueue two executions directly (max_attempts=1 each so each attempt
	// exhausts its retries and calls handleFailure → UpdateFailureCount).
	const failSchema = "public"
	queueRepo := repository.NewQueueRepo(pool)
	for i := 0; i < 2; i++ {
		item := &domain.ExecutionQueueItem{
			ClientPrefix:    prefix,
			WorkflowName:    name,
			IntegrationType: domain.IntegrationTypeREST,
			PoolName:        domain.DefaultRoutingKey,
			MaxAttempts:     1,
		}
		require.NoError(t, queueRepo.Enqueue(ctx, failSchema, item), "enqueue item %d", i+1)
	}

	// Wait for the dispatcher to process both items and deactivate the workflow.
	require.Eventually(t, func() bool {
		var active string
		row := pool.QueryRow(ctx,
			`SELECT active FROM public.workflow
			 WHERE client_prefix = $1 AND workflow_name = $2`,
			prefix, name)
		return row.Scan(&active) == nil && active == string(domain.ActiveStatusNo)
	}, 10*time.Second, 200*time.Millisecond, "workflow should be deactivated after 2 failures")

	// Also verify consecutive_failure_count reached 2.
	var count int
	err = pool.QueryRow(ctx,
		`SELECT consecutive_failure_count FROM public.workflow
		 WHERE client_prefix = $1 AND workflow_name = $2`,
		prefix, name).Scan(&count)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, count, 2, "consecutive_failure_count must be >= 2")

	// The workflow should now return 503 when executed via REST.
	resp = doJSON(t, client, http.MethodPost,
		fmt.Sprintf("%s/%s/%s", srv.URL, prefix, name), nil)
	body = readBody(t, resp)
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode,
		"inactive workflow should return 503: %s", body)

	// Cleanup.
	doJSON(t, client, http.MethodDelete, base+"/"+name, nil)
}
