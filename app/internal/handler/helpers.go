// Package handler provides all HTTP request handlers for the management API.
// Handlers are thin: they decode inputs, call the service layer, and encode outputs.
package handler

import (
	"encoding/json"
	"net/http"

	"gohnnect.internal/gohnnect/internal/repository"
)

// writeJSON encodes v as JSON and writes it to w with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError writes a standard JSON error response.
func writeError(w http.ResponseWriter, status int, message, code string) {
	writeJSON(w, status, map[string]string{"error": message, "code": code})
}

// decodeJSON decodes a JSON request body into v. Returns false and writes an error on failure.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error(), "BAD_REQUEST")
		return false
	}
	return true
}

// mapRepoErr maps repository errors to HTTP status codes.
func mapRepoErr(w http.ResponseWriter, err error) {
	switch err {
	case repository.ErrNotFound:
		writeError(w, http.StatusNotFound, "not found", "NOT_FOUND")
	case repository.ErrConflict:
		writeError(w, http.StatusConflict, "conflict", "CONFLICT")
	default:
		writeError(w, http.StatusInternalServerError, "internal error", "INTERNAL_ERROR")
	}
}
