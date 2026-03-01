package handler

import (
	"net/http"
	"strconv"

	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/repository"
)

// monitoringHandler handles monitoring read endpoints.
// Monitoring is written by the executor; this handler exposes read-only views.
type monitoringHandler struct {
	repo          *repository.MonitoringRepo
	defaultSchema string
}

// NewMonitoring creates a monitoringHandler.
func NewMonitoring(repo *repository.MonitoringRepo, defaultSchema string) *monitoringHandler {
	return &monitoringHandler{repo: repo, defaultSchema: defaultSchema}
}

func (h *monitoringHandler) schema(clientPrefix string) string {
	if h.defaultSchema != "" {
		return h.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// List handles GET /{clientPrefix}/monitoring
// Query params: limit (default 50), offset (default 0)
func (h *monitoringHandler) List(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	limit := queryInt(r, "limit", 50)
	offset := queryInt(r, "offset", 0)

	processes, err := h.repo.ListProcesses(r.Context(), h.schema(clientPrefix), clientPrefix, limit, offset)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	if processes == nil {
		processes = []domain.MonitoringProcess{}
	}
	writeJSON(w, http.StatusOK, processes)
}

// Get handles GET /{clientPrefix}/monitoring/{id}
func (h *monitoringHandler) Get(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	id := r.PathValue("id")

	p, err := h.repo.GetProcess(r.Context(), h.schema(clientPrefix), clientPrefix, id)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// ListByWorkflow handles GET /{clientPrefix}/monitoring/by-workflow/{workflow}
// Query params: limit (default 50), offset (default 0)
func (h *monitoringHandler) ListByWorkflow(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflow := r.PathValue("workflow")
	limit := queryInt(r, "limit", 50)
	offset := queryInt(r, "offset", 0)

	processes, err := h.repo.ListProcessesByWorkflow(r.Context(), h.schema(clientPrefix), clientPrefix, workflow, limit, offset)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	if processes == nil {
		processes = []domain.MonitoringProcess{}
	}
	writeJSON(w, http.StatusOK, processes)
}

// queryInt reads an integer query parameter, returning def if absent or invalid.
func queryInt(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
