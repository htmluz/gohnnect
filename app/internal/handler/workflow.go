package handler

import (
	"encoding/json"
	"net/http"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/middleware"
	"gohnnect.internal/gohnnect/internal/repository"
	"gohnnect.internal/gohnnect/internal/service"
)

// workflowHandler handles workflow management endpoints.
type workflowHandler struct {
	svc *service.WorkflowService
	vs  *repository.DBVersionStore
}

// NewWorkflow creates a new workflowHandler.
func NewWorkflow(svc *service.WorkflowService, vs *repository.DBVersionStore) *workflowHandler {
	return &workflowHandler{svc: svc, vs: vs}
}

// List handles GET /{clientPrefix}/workflows
func (h *workflowHandler) List(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflows, err := h.svc.List(r.Context(), clientPrefix)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	if workflows == nil {
		workflows = []domain.Workflow{}
	}
	writeJSON(w, http.StatusOK, workflows)
}

// Get handles GET /{clientPrefix}/workflows/{workflowName}
func (h *workflowHandler) Get(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")
	wf, err := h.svc.GetStaging(r.Context(), clientPrefix, workflowName)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

// Create handles POST /{clientPrefix}/workflows
func (h *workflowHandler) Create(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	var wf domain.WorkflowStaging
	if !decodeJSON(w, r, &wf) {
		return
	}
	wf.ClientPrefix = clientPrefix

	identity := middleware.IdentityFromContext(r.Context())
	username := ""
	if identity != nil {
		username = identity.Username
	}

	if err := h.svc.Create(r.Context(), &wf, username); err != nil {
		if err == repository.ErrConflict {
			writeError(w, http.StatusConflict, "workflow already exists", "CONFLICT")
			return
		}
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

// Save handles PUT /{clientPrefix}/workflows/{workflowName}
func (h *workflowHandler) Save(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")

	var wf domain.WorkflowStaging
	if !decodeJSON(w, r, &wf) {
		return
	}
	wf.ClientPrefix = clientPrefix
	wf.WorkflowName = workflowName

	identity := middleware.IdentityFromContext(r.Context())
	username := ""
	if identity != nil {
		username = identity.Username
	}

	if err := h.svc.Save(r.Context(), &wf, username); err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

// Delete handles DELETE /{clientPrefix}/workflows/{workflowName}
func (h *workflowHandler) Delete(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")

	identity := middleware.IdentityFromContext(r.Context())
	username := ""
	if identity != nil {
		username = identity.Username
	}

	if err := h.svc.Delete(r.Context(), clientPrefix, workflowName, username); err != nil {
		mapRepoErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Apply handles POST /{clientPrefix}/workflows/apply/{workflowName}
func (h *workflowHandler) Apply(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")

	identity := middleware.IdentityFromContext(r.Context())
	username := ""
	if identity != nil {
		username = identity.Username
	}

	if err := h.svc.ApplyToMain(r.Context(), clientPrefix, workflowName, username); err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "applied"})
}

// ListHistoric handles GET /{clientPrefix}/workflows/historic/{workflowName}
func (h *workflowHandler) ListHistoric(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")

	schema := h.svc.SchemaFor(clientPrefix)
	versions, err := h.vs.ListVersions(r.Context(), schema, clientPrefix, workflowName)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	if versions == nil {
		versions = []domain.VersionSummary{}
	}
	writeJSON(w, http.StatusOK, versions)
}

// ReadHistoric handles GET /{clientPrefix}/workflows/historic/read/{id}
func (h *workflowHandler) ReadHistoric(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	versionID := r.PathValue("id")

	schema := h.svc.SchemaFor(clientPrefix)
	def, err := h.vs.GetVersion(r.Context(), schema, clientPrefix, "", versionID)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, def)
}

// Rollback handles POST /{clientPrefix}/workflows/historic/rollback/{workflowName}/{id}
func (h *workflowHandler) Rollback(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")
	versionID := r.PathValue("id")

	if err := h.svc.RollbackStaging(r.Context(), clientPrefix, workflowName, versionID); err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "rolled back"})
}

// Diff handles POST /{clientPrefix}/workflows/diff/{workflowName}
// Checks whether the provided body differs from current staging (MD5).
func (h *workflowHandler) Diff(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")

	var body domain.WorkflowStaging
	if !decodeJSON(w, r, &body) {
		return
	}

	bodyHash, stagingHash, err := h.svc.DiffBodyVsStaging(r.Context(), clientPrefix, workflowName, &body)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"bodyHash":    bodyHash,
		"stagingHash": stagingHash,
		"changed":     boolStr(bodyHash != stagingHash),
	})
}

// MainDiff handles POST /{clientPrefix}/workflows/mainDiff/{workflowName}
// Checks whether staging differs from current main (MD5).
func (h *workflowHandler) MainDiff(w http.ResponseWriter, r *http.Request) {
	clientPrefix := r.PathValue("clientPrefix")
	workflowName := r.PathValue("workflowName")
	stagingHash, mainHash, err := h.svc.DiffStagingVsMain(r.Context(), clientPrefix, workflowName)
	if err != nil {
		mapRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"stagingHash": stagingHash,
		"mainHash":    mainHash,
		"changed":     boolStr(stagingHash != mainHash),
	})
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// Compile handles POST /{clientPrefix}/workflows/compile
// It parses and validates the provided workflow body without saving it.
// Returns 200 with the compile message list on success.
// Returns 400 if any CRITICAL message is found.
func (h *workflowHandler) Compile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StarterAction json.RawMessage `json:"starteraction"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	msgs := h.svc.CompileStaging(req.StarterAction)
	hasCritical := false
	for _, m := range msgs {
		if m.Severity == domain.CompileSeverityCritical {
			hasCritical = true
			break
		}
	}

	status := http.StatusOK
	if hasCritical {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, msgs)
}
