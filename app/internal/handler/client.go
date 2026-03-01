package handler

import (
	"net/http"

	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/repository"
)

// clientHandler handles client (tenant) management endpoints.
// Phase 7 scope: read-only (Get, List) + scheduling eligibility check.
type clientHandler struct {
	repo          *repository.ClientRepo
	defaultSchema string
}

// NewClient creates a clientHandler.
func NewClient(repo *repository.ClientRepo, defaultSchema string) *clientHandler {
	return &clientHandler{repo: repo, defaultSchema: defaultSchema}
}

func (h *clientHandler) schema(clientPrefix string) string {
	if h.defaultSchema != "" {
		return h.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// Get handles GET /common/clients/{urlPrefix}
// Returns the client record for the given URL prefix.
func (h *clientHandler) Get(w http.ResponseWriter, r *http.Request) {
	urlPrefix := r.PathValue("urlPrefix")
	// Client table is platform-wide; use the public/default schema.
	c, err := h.repo.GetByURLPrefix(r.Context(), h.schema(urlPrefix), urlPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// SchedulingEligible handles GET /common/clients/{urlPrefix}/scheduling-eligible
// Returns whether the client is eligible for job scheduling (active, platform=S, cutdate in past).
func (h *clientHandler) SchedulingEligible(w http.ResponseWriter, r *http.Request) {
	urlPrefix := r.PathValue("urlPrefix")
	eligible, err := h.repo.IsEligibleForScheduling(r.Context(), h.schema(urlPrefix), urlPrefix)
	if err != nil {
		if err == repository.ErrNotFound {
			writeError(w, http.StatusNotFound, "client not found", "NOT_FOUND")
			return
		}
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"eligible": eligible})
}
