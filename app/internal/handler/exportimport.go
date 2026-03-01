package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"gohnnect.internal/gohnnect/internal/service"
)

// exportImportHandler handles export and import HTTP endpoints.
type exportImportHandler struct {
	svc *service.ExportImportService
}

// NewExportImport creates an exportImportHandler.
func NewExportImport(svc *service.ExportImportService) *exportImportHandler {
	return &exportImportHandler{svc: svc}
}

// ---- Workflow ---------------------------------------------------------------

// ExportWorkflowItem handles POST /{clientPrefix}/workflows/export-item/{workflowName}
func (h *exportImportHandler) ExportWorkflowItem(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")

	blob, err := h.svc.ExportWorkflowItem(r.Context(), clientPrefix, workflowName)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"data": blob})
}

// ExportWorkflowAll handles POST /{clientPrefix}/workflows/export-all
func (h *exportImportHandler) ExportWorkflowAll(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")

	blob, err := h.svc.ExportWorkflowAll(r.Context(), clientPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"data": blob})
}

// ImportWorkflowAll handles POST /{clientPrefix}/workflows/import-all
func (h *exportImportHandler) ImportWorkflowAll(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")

	blob, err := readImportBlob(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "BAD_REQUEST")
		return
	}

	count, err := h.svc.ImportWorkflows(r.Context(), clientPrefix, blob)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "IMPORT_FAILED")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": count})
}

// ---- Credential -------------------------------------------------------------

// ExportCredentialItem handles POST /{clientPrefix}/credentials/export-item/{credentialName}
func (h *exportImportHandler) ExportCredentialItem(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	credName := r.PathValue("credentialName")

	blob, err := h.svc.ExportCredentialItem(r.Context(), clientPrefix, credName)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"data": blob})
}

// ExportCredentialAll handles POST /{clientPrefix}/credentials/export-all
func (h *exportImportHandler) ExportCredentialAll(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")

	blob, err := h.svc.ExportCredentialAll(r.Context(), clientPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"data": blob})
}

// ImportCredentialAll handles POST /{clientPrefix}/credentials/import-all
func (h *exportImportHandler) ImportCredentialAll(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")

	blob, err := readImportBlob(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "BAD_REQUEST")
		return
	}

	count, err := h.svc.ImportCredentials(r.Context(), clientPrefix, blob)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "IMPORT_FAILED")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": count})
}

// ---- Parameter --------------------------------------------------------------

// ExportParameterItem handles POST /{clientPrefix}/parameters/export-item/{parameterName}
func (h *exportImportHandler) ExportParameterItem(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	paramName := r.PathValue("parameterName")

	blob, err := h.svc.ExportParameterItem(r.Context(), clientPrefix, paramName)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"data": blob})
}

// ExportParameterAll handles POST /{clientPrefix}/parameters/export-all
func (h *exportImportHandler) ExportParameterAll(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")

	blob, err := h.svc.ExportParameterAll(r.Context(), clientPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"data": blob})
}

// ImportParameterAll handles POST /{clientPrefix}/parameters/import-all
func (h *exportImportHandler) ImportParameterAll(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")

	blob, err := readImportBlob(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "BAD_REQUEST")
		return
	}

	count, err := h.svc.ImportParameters(r.Context(), clientPrefix, blob)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "IMPORT_FAILED")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": count})
}

// ---- helpers ----------------------------------------------------------------

// importRequest is the expected body for import endpoints.
type importRequest struct {
	Data string `json:"data"`
}

// readImportBlob reads and validates the import request body.
func readImportBlob(r *http.Request) (string, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 50*1024*1024)) // 50 MB limit
	if err != nil {
		return "", err
	}
	defer r.Body.Close()

	var req importRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return "", err
	}
	if req.Data == "" {
		return "", errMissingData
	}
	return req.Data, nil
}

var errMissingData = &importError{msg: "missing 'data' field in request body"}

type importError struct{ msg string }

func (e *importError) Error() string { return e.msg }
