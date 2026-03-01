package handler

import (
	"encoding/base64"
	"net/http"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/middleware"
	"gohnnect.internal/gohnnect/internal/service"
)

// fromtoHandler handles from-to mapping endpoints.
type fromtoHandler struct {
	svc *service.FromToService
}

// NewFromTo creates a fromtoHandler.
func NewFromTo(svc *service.FromToService) *fromtoHandler {
	return &fromtoHandler{svc: svc}
}

// List handles GET /{clientPrefix}/fromto/{collection}
func (h *fromtoHandler) List(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	collection := r.PathValue("collection")
	items, err := h.svc.ListByCollection(r.Context(), clientPrefix, collection)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// Get handles GET /{clientPrefix}/fromto/{collection}/{from}
// The `from` path segment is Base64-encoded so it can carry arbitrary characters.
func (h *fromtoHandler) Get(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	collection := r.PathValue("collection")
	fromEncoded := r.PathValue("from")

	from, err := base64.StdEncoding.DecodeString(fromEncoded)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid base64 in 'from' path segment", "BAD_REQUEST")
		return
	}

	ft, err := h.svc.Get(r.Context(), clientPrefix, collection, string(from))
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ft)
}

// Create handles POST /{clientPrefix}/fromto
func (h *fromtoHandler) Create(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	var ft domain.FromTo
	if !decodeJSON(w, r, &ft) {
		return
	}
	ft.ClientPrefix = clientPrefix

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		ft.LastModifiedBy = identity.Username
	}

	if err := h.svc.Create(r.Context(), &ft); err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ft)
}

// Update handles PUT /{clientPrefix}/fromto/{collection}/{from}
func (h *fromtoHandler) Update(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	collection := r.PathValue("collection")
	fromEncoded := r.PathValue("from")

	from, err := base64.StdEncoding.DecodeString(fromEncoded)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid base64 in 'from' path segment", "BAD_REQUEST")
		return
	}

	var ft domain.FromTo
	if !decodeJSON(w, r, &ft) {
		return
	}
	ft.ClientPrefix = clientPrefix
	ft.Collection = collection
	ft.From = string(from)

	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		ft.LastModifiedBy = identity.Username
	}

	if err := h.svc.Update(r.Context(), &ft); err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ft)
}

// Delete handles DELETE /{clientPrefix}/fromto/{collection}/{from}
func (h *fromtoHandler) Delete(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	collection := r.PathValue("collection")
	fromEncoded := r.PathValue("from")

	from, err := base64.StdEncoding.DecodeString(fromEncoded)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid base64 in 'from' path segment", "BAD_REQUEST")
		return
	}

	username := ""
	identity := middleware.IdentityFromContext(r.Context())
	if identity != nil {
		username = identity.Username
	}

	if err := h.svc.Delete(r.Context(), clientPrefix, collection, string(from), username); err != nil {
		mapRepoErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
