package handler

import (
	"net/http"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/middleware"
	"gohnnect.internal/gohnnect/internal/repository"
	"gohnnect.internal/gohnnect/internal/service"
)

// crudDatabaseHandler handles external database configuration endpoints.
type crudDatabaseHandler struct {
	svc *service.CrudDatabaseService
}

// NewCrudDatabase creates a crudDatabaseHandler.
func NewCrudDatabase(svc *service.CrudDatabaseService) *crudDatabaseHandler {
	return &crudDatabaseHandler{svc: svc}
}

// List handles GET /{clientPrefix}/cruddatabase
func (h *crudDatabaseHandler) List(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	configs, err := h.svc.List(r.Context(), clientPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, configs)
}

// Get handles GET /{clientPrefix}/cruddatabase/{tenant}
func (h *crudDatabaseHandler) Get(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	tenant := r.PathValue("tenant")
	d, err := h.svc.GetForAPI(r.Context(), clientPrefix, tenant)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// Create handles POST /{clientPrefix}/cruddatabase
func (h *crudDatabaseHandler) Create(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	var d domain.DatabaseConfig
	if !decodeJSON(w, r, &d) {
		return
	}
	d.ClientPrefix = clientPrefix

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		d.LastModifiedBy = identity.Username
	}

	if err := h.svc.Create(r.Context(), &d); err != nil {
		if err == repository.ErrConflict {
			writeError(w, http.StatusConflict, "database configuration already exists", "CONFLICT")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error(), "BAD_REQUEST")
		return
	}
	d.URLConnection = "" // never echo back encrypted value
	writeJSON(w, http.StatusOK, d)
}

// Update handles PUT /{clientPrefix}/cruddatabase/{tenant}
func (h *crudDatabaseHandler) Update(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	tenant := r.PathValue("tenant")
	var d domain.DatabaseConfig
	if !decodeJSON(w, r, &d) {
		return
	}
	d.ClientPrefix = clientPrefix
	d.Tenant = tenant

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		d.LastModifiedBy = identity.Username
	}

	if err := h.svc.Update(r.Context(), &d); err != nil {
		mapRepoErr(w, err)
		return
	}
	d.URLConnection = ""
	writeJSON(w, http.StatusOK, d)
}

// Delete handles DELETE /{clientPrefix}/cruddatabase/{tenant}
func (h *crudDatabaseHandler) Delete(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	tenant := r.PathValue("tenant")

	username := ""
	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		username = identity.Username
	}

	if err := h.svc.Delete(r.Context(), clientPrefix, tenant, username); err != nil {
		mapRepoErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// TestConnection handles POST /{clientPrefix}/cruddatabase/test-connection
func (h *crudDatabaseHandler) TestConnection(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	var d domain.DatabaseConfig
	if !decodeJSON(w, r, &d) {
		return
	}
	d.ClientPrefix = clientPrefix

	if err := h.svc.TestConnection(r.Context(), clientPrefix, &d); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "CONNECTION_FAILED")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Classnames handles GET /cruddatabase/classnames
func (h *crudDatabaseHandler) Classnames(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.svc.Classnames())
}
