package handler

import (
	"net/http"

	"gohnnect.internal/gohnnect/internal/repository"
	"gohnnect.internal/gohnnect/internal/service"
)

// sequenceHandler handles sequence management endpoints.
type sequenceHandler struct {
	svc *service.SequenceService
}

// NewSequence creates a sequenceHandler.
func NewSequence(svc *service.SequenceService) *sequenceHandler {
	return &sequenceHandler{svc: svc}
}

// Get handles GET /{clientPrefix}/sequences/{identifier}
// Returns the current sequence value without incrementing.
func (h *sequenceHandler) Get(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	identifier := r.PathValue("identifier")

	seq, err := h.svc.Get(r.Context(), clientPrefix, identifier)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, seq)
}

// Next handles POST /{clientPrefix}/sequences/{identifier}/next
// Atomically increments the sequence and returns the new value.
// Creates the sequence at 1 if it does not exist yet.
func (h *sequenceHandler) Next(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	identifier := r.PathValue("identifier")

	value, err := h.svc.Next(r.Context(), clientPrefix, identifier)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"value": value})
}

// Reset handles PUT /{clientPrefix}/sequences/{identifier}
// Sets the sequence to an explicit value provided in the request body.
func (h *sequenceHandler) Reset(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	identifier := r.PathValue("identifier")

	var body struct {
		Value int64 `json:"value"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	if err := h.svc.Reset(r.Context(), clientPrefix, identifier, body.Value); err != nil {
		if err == repository.ErrNotFound {
			writeError(w, http.StatusNotFound, "sequence not found", "NOT_FOUND")
			return
		}
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "reset", "value": body.Value})
}

// Delete handles DELETE /{clientPrefix}/sequences/{identifier}
func (h *sequenceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	identifier := r.PathValue("identifier")

	if err := h.svc.Delete(r.Context(), clientPrefix, identifier); err != nil {
		mapRepoErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
