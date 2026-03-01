package handler

import (
	"net/http"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/executor"
	"gohnnect.internal/gohnnect/internal/repository"

	"log/slog"
)

// executorHandler handles executor management endpoints.
// Executor tables are platform-wide (not per-tenant), so they always use the public schema.
type executorHandler struct {
	repo    *repository.ExecutorRepo
	schema  string // public schema name (always "public" or configurable)
	actions *executor.ActionRegistry
	bridge  executor.JavaBridge
	logger  *slog.Logger
}

// NewExecutor creates an executorHandler.
func NewExecutor(repo *repository.ExecutorRepo, schema string) *executorHandler {
	if schema == "" {
		schema = "public"
	}
	return &executorHandler{repo: repo, schema: schema}
}

// SetActionRegistry attaches the native action registry so it can be listed via HTTP.
func (h *executorHandler) SetActionRegistry(r *executor.ActionRegistry) {
	h.actions = r
}

// SetBridge attaches the Java bridge so actions can be queried.
func (h *executorHandler) SetBridge(b executor.JavaBridge, logger *slog.Logger) {
	h.bridge = b
	h.logger = logger
}

// ListPools handles GET /common/executor/pools
func (h *executorHandler) ListPools(w http.ResponseWriter, r *http.Request) {
	pools, err := h.repo.ListPools(r.Context(), h.schema)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	if pools == nil {
		pools = []domain.ExecutorPool{}
	}
	writeJSON(w, http.StatusOK, pools)
}

// ListExecutors handles GET /common/executor/registry
func (h *executorHandler) ListExecutors(w http.ResponseWriter, r *http.Request) {
	executors, err := h.repo.ListAll(r.Context(), h.schema)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	if executors == nil {
		executors = []domain.ExecutorRegistry{}
	}
	writeJSON(w, http.StatusOK, executors)
}

// Register handles POST /common/executor/register
// Called by Java executor pods on startup.
func (h *executorHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Address  string `json:"address"`
		PoolName string `json:"poolName"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Address == "" || req.PoolName == "" {
		writeError(w, http.StatusBadRequest, "address and poolName are required", "BAD_REQUEST")
		return
	}
	if err := h.repo.RegisterExecutor(r.Context(), h.schema, req.Address, req.PoolName); err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "registered"})
}

// Metrics handles POST /common/executor/metrics
// Called periodically by each Java executor pod to push health metrics.
func (h *executorHandler) Metrics(w http.ResponseWriter, r *http.Request) {
	var req repository.MetricsPushParams
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Address == "" {
		writeError(w, http.StatusBadRequest, "address is required", "BAD_REQUEST")
		return
	}
	if err := h.repo.UpdateMetrics(r.Context(), h.schema, req); err != nil {
		if err == repository.ErrNotFound {
			writeError(w, http.StatusNotFound, "executor not registered", "NOT_FOUND")
			return
		}
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// GetTenantPool handles GET /common/executor/pool/{clientPrefix}
func (h *executorHandler) GetTenantPool(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	poolName, err := h.repo.GetPoolForTenant(r.Context(), h.schema, clientPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"poolName": poolName})
}

// AssignTenantPool handles PUT /common/executor/pool/{clientPrefix}
func (h *executorHandler) AssignTenantPool(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	var req struct {
		PoolName string `json:"poolName"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.PoolName == "" {
		writeError(w, http.StatusBadRequest, "poolName is required", "BAD_REQUEST")
		return
	}
	if err := h.repo.AssignTenantToPool(r.Context(), h.schema, clientPrefix, req.PoolName); err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "assigned"})
}

// ListNativeActions handles GET /common/executor/native-actions
// Returns a sorted list of all native Go action type strings registered in the platform.
func (h *executorHandler) ListNativeActions(w http.ResponseWriter, r *http.Request) {
	if h.actions == nil {
		writeJSON(w, http.StatusOK, []string{})
		return
	}
	writeJSON(w, http.StatusOK, h.actions.Keys())
}

// ListAllActions handles GET /common/executor/all-actions
// Returns all available actions (native Go + Java) with their metadata.
func (h *executorHandler) ListAllActions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	clientPrefix := r.URL.Query().Get("clientPrefix")
	if clientPrefix == "" {
		clientPrefix = "public"
	}

	var result []executor.ActionInfo

	// Add native Go actions
	if h.actions != nil {
		for _, actionType := range h.actions.Keys() {
			result = append(result, executor.ActionInfo{
				ActionType:  actionType,
				Category:    categorizeAction(actionType),
				Description: getActionDescription(actionType),
				IsNative:    true,
			})
		}
	}

	// Query Java executor for actions
	if h.bridge != nil {
		javaActions, err := h.bridge.ListActions(ctx, clientPrefix)
		if err != nil {
			h.logger.Warn("failed to list Java actions", "error", err)
		} else {
			result = append(result, javaActions...)
		}
	}

	writeJSON(w, http.StatusOK, result)
}

// categorizeAction returns a category for a native action based on its type.
func categorizeAction(actionType string) string {
	switch {
	case contains(actionType, "String"):
		return "string"
	case contains(actionType, "Date") || contains(actionType, "Time"):
		return "datetime"
	case contains(actionType, "List") || contains(actionType, "Map") || contains(actionType, "Collection"):
		return "collection"
	case contains(actionType, "For") || contains(actionType, "If") || contains(actionType, "Try") || contains(actionType, "While") || contains(actionType, "Goto"):
		return "flow_control"
	case contains(actionType, "WebService") || contains(actionType, "REST") || contains(actionType, "SOAP") || contains(actionType, "HTTP"):
		return "http"
	case contains(actionType, "Database") || contains(actionType, "Query"):
		return "database"
	case contains(actionType, "Parameter"):
		return "parameter"
	case contains(actionType, "UUID") || contains(actionType, "Random"):
		return "misc"
	default:
		return "unknown"
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func getActionDescription(actionType string) string {
	descriptions := map[string]string{
		"br.com.senior.plutaoapp.workflow.actions.CreateStringValueAction":             "Creates a string value and stores it in context",
		"br.com.senior.plutaoapp.workflow.actions.CreateEmptyListAction":               "Creates an empty list in context",
		"br.com.senior.plutaoapp.workflow.actions.CreateEmptyMapAction":                "Creates an empty map in context",
		"br.com.senior.plutaoapp.workflow.actions.AddObjectToListAction":               "Adds an object to a list in context",
		"br.com.senior.plutaoapp.workflow.actions.AddObjectToMapAction":                "Adds an object to a map in context",
		"br.com.senior.plutaoapp.workflow.actions.DateNowAction":                       "Gets the current date",
		"br.com.senior.plutaoapp.workflow.actions.LocalDateNowAction":                  "Gets the current local date",
		"br.com.senior.plutaoapp.workflow.actions.CreateRandomUUIDAction":              "Generates a random UUID",
		"br.com.senior.plutaoapp.workflow.actions.ForAction":                           "Iterates over a list",
		"br.com.senior.plutaoapp.workflow.actions.ForMapAction":                        "Iterates over a map",
		"br.com.senior.plutaoapp.workflow.actions.TryCatchAction":                      "Try-catch block for error handling",
		"br.com.senior.plutaoapp.workflow.actions.IfAction":                            "Conditional if-else logic",
		"br.com.senior.plutaoapp.workflow.actions.WebServiceRestAction":                "Makes a REST HTTP call",
		"br.com.senior.plutaoapp.workflow.actions.ConvertJsonStringToJsonObjectAction": "Parses JSON string to object",
		"br.com.senior.plutaoapp.workflow.actions.ConvertObjectToJsonStringAction":     "Serializes object to JSON string",
		"br.com.senior.plutaoapp.workflow.actions.ParameterAction":                     "Retrieves a workflow parameter",
		"br.com.senior.plutaoapp.workflow.actions.ParameterCollectionAction":           "Retrieves workflow parameters as collection",
	}
	if desc, ok := descriptions[actionType]; ok {
		return desc
	}
	return "Native Go action"
}
