package handler

import (
	"net/http"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/middleware"
	"gohnnect.internal/gohnnect/internal/repository"
	"gohnnect.internal/gohnnect/internal/service"
)

// credentialHandler handles credential management endpoints.
type credentialHandler struct {
	svc *service.CredentialService
}

// NewCredential creates a credentialHandler.
func NewCredential(svc *service.CredentialService) *credentialHandler {
	return &credentialHandler{svc: svc}
}

// List handles GET /{clientPrefix}/credentials
func (h *credentialHandler) List(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	creds, err := h.svc.List(r.Context(), clientPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, creds)
}

// Get handles GET /{clientPrefix}/credentials/{name}
func (h *credentialHandler) Get(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	name := r.PathValue("name")
	c, err := h.svc.GetForAPI(r.Context(), clientPrefix, name)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// Create handles POST /{clientPrefix}/credentials
func (h *credentialHandler) Create(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	var c domain.Credential
	if !decodeJSON(w, r, &c) {
		return
	}
	c.ClientPrefix = clientPrefix

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		c.LastModifiedBy = identity.Username
	}

	if err := h.svc.Create(r.Context(), &c); err != nil {
		if err == repository.ErrConflict {
			writeError(w, http.StatusConflict, "credential already exists", "CONFLICT")
			return
		}
		mapRepoErr(w, err)
		return
	}
	c.Password = "" // never echo back encrypted value
	writeJSON(w, http.StatusOK, c)
}

// Update handles PUT /{clientPrefix}/credentials/{name}
func (h *credentialHandler) Update(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	name := r.PathValue("name")
	var c domain.Credential
	if !decodeJSON(w, r, &c) {
		return
	}
	c.ClientPrefix = clientPrefix
	c.Name = name

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		c.LastModifiedBy = identity.Username
	}

	if err := h.svc.Update(r.Context(), &c); err != nil {
		mapRepoErr(w, err)
		return
	}
	c.Password = ""
	writeJSON(w, http.StatusOK, c)
}

// Delete handles DELETE /{clientPrefix}/credentials/{name}
func (h *credentialHandler) Delete(w http.ResponseWriter, r *http.Request) {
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
