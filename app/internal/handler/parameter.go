package handler

import (
	"net/http"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/middleware"
	"gohnnect.internal/gohnnect/internal/repository"
	"gohnnect.internal/gohnnect/internal/service"
)

// parameterHandler handles parameter management endpoints.
type parameterHandler struct {
	svc *service.ParameterService
}

// NewParameter creates a parameterHandler.
func NewParameter(svc *service.ParameterService) *parameterHandler {
	return &parameterHandler{svc: svc}
}

// List handles GET /{clientPrefix}/parameters
func (h *parameterHandler) List(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	params, err := h.svc.List(r.Context(), clientPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, params)
}

// Get handles GET /{clientPrefix}/parameters/{name}
func (h *parameterHandler) Get(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	name := r.PathValue("name")
	p, err := h.svc.GetForAPI(r.Context(), clientPrefix, name)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// Create handles POST /{clientPrefix}/parameters
func (h *parameterHandler) Create(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	var p domain.Parameter
	if !decodeJSON(w, r, &p) {
		return
	}
	p.ClientPrefix = clientPrefix

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		p.LastModifiedBy = identity.Username
	}

	if err := h.svc.Create(r.Context(), &p); err != nil {
		if err == repository.ErrConflict {
			writeError(w, http.StatusConflict, "parameter already exists", "CONFLICT")
			return
		}
		mapRepoErr(w, err)
		return
	}
	p.Value = "" // never echo back encrypted value
	writeJSON(w, http.StatusOK, p)
}

// Update handles PUT /{clientPrefix}/parameters/{name}
func (h *parameterHandler) Update(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	name := r.PathValue("name")
	var p domain.Parameter
	if !decodeJSON(w, r, &p) {
		return
	}
	p.ClientPrefix = clientPrefix
	p.Name = name

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		p.LastModifiedBy = identity.Username
	}

	if err := h.svc.Update(r.Context(), &p); err != nil {
		mapRepoErr(w, err)
		return
	}
	p.Value = ""
	writeJSON(w, http.StatusOK, p)
}

// Delete handles DELETE /{clientPrefix}/parameters/{name}
func (h *parameterHandler) Delete(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	name := r.PathValue("name")

	username := ""
	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		username = identity.Username
	}

	if err := h.svc.Delete(r.Context(), clientPrefix, name, username); err != nil {
		mapRepoErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
