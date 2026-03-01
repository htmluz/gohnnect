package handler

import (
	"net/http"
	"strconv"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/middleware"
	"gohnnect.internal/gohnnect/internal/service"
)

// aiCatalogHandler handles AI catalog endpoints.
type aiCatalogHandler struct {
	svc *service.AICatalogService
}

// NewAICatalog creates an aiCatalogHandler.
func NewAICatalog(svc *service.AICatalogService) *aiCatalogHandler {
	return &aiCatalogHandler{svc: svc}
}

// List handles GET /{clientPrefix}/ai-catalog
func (h *aiCatalogHandler) List(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	items, err := h.svc.List(r.Context(), clientPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// Get handles GET /{clientPrefix}/ai-catalog/{id}
func (h *aiCatalogHandler) Get(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number", "BAD_REQUEST")
		return
	}
	a, err := h.svc.GetByID(r.Context(), clientPrefix, id)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// Create handles POST /{clientPrefix}/ai-catalog
func (h *aiCatalogHandler) Create(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	var a domain.AIConfig
	if !decodeJSON(w, r, &a) {
		return
	}
	a.ClientPrefix = clientPrefix

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		a.LastModifiedBy = identity.Username
	}

	if err := h.svc.Create(r.Context(), &a); err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// Update handles PUT /{clientPrefix}/ai-catalog/{id}
func (h *aiCatalogHandler) Update(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number", "BAD_REQUEST")
		return
	}

	var a domain.AIConfig
	if !decodeJSON(w, r, &a) {
		return
	}
	a.ClientPrefix = clientPrefix
	a.ID = id

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		a.LastModifiedBy = identity.Username
	}

	if err := h.svc.Update(r.Context(), &a); err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// Delete handles DELETE /{clientPrefix}/ai-catalog/{id}
func (h *aiCatalogHandler) Delete(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id must be a number", "BAD_REQUEST")
		return
	}

	username := ""
	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		username = identity.Username
	}

	if err := h.svc.Delete(r.Context(), clientPrefix, id, username); err != nil {
		mapRepoErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
