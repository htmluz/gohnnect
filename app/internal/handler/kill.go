package handler

import (
	"net/http"

	"gohnnect.internal/gohnnect/internal/executor"
)

// Kill handles PUT /common/kill/{clientPrefix}/{id} — cancels a running execution.
type Kill struct {
	registry *executor.CancelRegistry
}

// NewKill creates a Kill handler.
func NewKill(registry *executor.CancelRegistry) *Kill {
	return &Kill{registry: registry}
}

// Cancel handles PUT /common/kill/{clientPrefix}/{id}.
// It signals the running execution identified by {id} to stop.
// Responds 200 if found and cancelled, 404 if the process ID is not registered.
func (h *Kill) Cancel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing process id", "BAD_REQUEST")
		return
	}

	if !h.registry.IsRegistered(id) {
		writeError(w, http.StatusNotFound, "execution not found or already finished", "NOT_FOUND")
		return
	}

	h.registry.Cancel(id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "cancelled", "id": id})
}
