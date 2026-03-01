package handler

import (
	"net/http"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/executor"
	"gohnnect.internal/gohnnect/internal/repository"
)

// executorHandler handles executor management endpoints.
// Executor tables are platform-wide (not per-tenant), so they always use the public schema.
type executorHandler struct {
	repo    *repository.ExecutorRepo
	schema  string // public schema name (always "public" or configurable)
	actions *executor.ActionRegistry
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
