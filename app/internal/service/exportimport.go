package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"gohnnect.internal/gohnnect/internal/crypto"
	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/repository"
)

// ExportImportService handles export and import of workflows, credentials, and parameters.
// Export serialises the resources to JSON and encrypts the blob with AES-256-GCM.
// Import decrypts the blob, deserialises, and upserts each resource.
type ExportImportService struct {
	workflowRepo   *repository.WorkflowRepo
	credentialRepo *repository.CredentialRepo
	parameterRepo  *repository.ParameterRepo
	cryptoPasswd   string
	defaultSchema  string
	logger         *slog.Logger
}

// NewExportImportService creates an ExportImportService.
func NewExportImportService(
	workflowRepo *repository.WorkflowRepo,
	credentialRepo *repository.CredentialRepo,
	parameterRepo *repository.ParameterRepo,
	cryptoPasswd string,
	defaultSchema string,
	logger *slog.Logger,
) *ExportImportService {
	return &ExportImportService{
		workflowRepo:   workflowRepo,
		credentialRepo: credentialRepo,
		parameterRepo:  parameterRepo,
		cryptoPasswd:   cryptoPasswd,
		defaultSchema:  defaultSchema,
		logger:         logger,
	}
}

func (s *ExportImportService) schema(clientPrefix string) string {
	if s.defaultSchema != "" {
		return s.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// ---- Export payloads --------------------------------------------------------

// workflowExport is the plaintext payload for workflow exports.
type workflowExport struct {
	Workflows []domain.WorkflowStaging `json:"workflows"`
}

// credentialExport is the plaintext payload for credential exports.
// Passwords are stored already-encrypted (AES-256-GCM at rest).
type credentialExport struct {
	Credentials []domain.Credential `json:"credentials"`
}

// parameterExport is the plaintext payload for parameter exports.
// Values are stored already-encrypted (AES-256-GCM at rest).
type parameterExport struct {
	Parameters []domain.Parameter `json:"parameters"`
}

// ---- Workflow export/import -------------------------------------------------

// ExportWorkflowItem exports a single workflow (staging) as an encrypted blob.
func (s *ExportImportService) ExportWorkflowItem(ctx context.Context, clientPrefix, workflowName string) (string, error) {
	sch := s.schema(clientPrefix)
	w, err := s.workflowRepo.GetStaging(ctx, sch, clientPrefix, workflowName)
	if err != nil {
		return "", err
	}
	return s.encryptPayload(workflowExport{Workflows: []domain.WorkflowStaging{*w}})
}

// ExportWorkflowAll exports all staging workflows for a tenant as an encrypted blob.
func (s *ExportImportService) ExportWorkflowAll(ctx context.Context, clientPrefix string) (string, error) {
	sch := s.schema(clientPrefix)
	workflows, err := s.workflowRepo.ListStagingByClient(ctx, sch, clientPrefix)
	if err != nil {
		return "", err
	}
	return s.encryptPayload(workflowExport{Workflows: workflows})
}

// ImportWorkflows decrypts the blob and upserts workflows into staging + main.
func (s *ExportImportService) ImportWorkflows(ctx context.Context, clientPrefix, encryptedBlob string) (int, error) {
	var payload workflowExport
	if err := s.decryptPayload(encryptedBlob, &payload); err != nil {
		return 0, fmt.Errorf("decrypt workflow import: %w", err)
	}

	sch := s.schema(clientPrefix)
	imported := 0

	for i := range payload.Workflows {
		w := &payload.Workflows[i]
		w.ClientPrefix = clientPrefix // override to destination tenant

		_, err := s.workflowRepo.GetStaging(ctx, sch, clientPrefix, w.WorkflowName)
		if errors.Is(err, repository.ErrNotFound) {
			// Create — inserts into both staging and main.
			if err := s.workflowRepo.Create(ctx, sch, w); err != nil {
				s.logger.Error("import workflow create failed", "workflow", w.WorkflowName, "error", err)
				return imported, fmt.Errorf("import workflow %q: %w", w.WorkflowName, err)
			}
		} else if err != nil {
			return imported, fmt.Errorf("import workflow %q: lookup: %w", w.WorkflowName, err)
		} else {
			// Update — save staging only.
			if err := s.workflowRepo.SaveStaging(ctx, sch, w); err != nil {
				s.logger.Error("import workflow update failed", "workflow", w.WorkflowName, "error", err)
				return imported, fmt.Errorf("import workflow %q: %w", w.WorkflowName, err)
			}
		}
		imported++
	}

	s.logger.Info("workflows imported", "clientPrefix", clientPrefix, "count", imported)
	return imported, nil
}

// ---- Credential export/import -----------------------------------------------

// ExportCredentialItem exports a single credential as an encrypted blob.
// The password is already encrypted at rest — it stays encrypted inside the blob.
func (s *ExportImportService) ExportCredentialItem(ctx context.Context, clientPrefix, credName string) (string, error) {
	sch := s.schema(clientPrefix)
	c, err := s.credentialRepo.GetByName(ctx, sch, clientPrefix, credName)
	if err != nil {
		return "", err
	}
	return s.encryptPayload(credentialExport{Credentials: []domain.Credential{*c}})
}

// ExportCredentialAll exports all credentials for a tenant as an encrypted blob.
func (s *ExportImportService) ExportCredentialAll(ctx context.Context, clientPrefix string) (string, error) {
	sch := s.schema(clientPrefix)
	creds, err := s.credentialRepo.List(ctx, sch, clientPrefix)
	if err != nil {
		return "", err
	}
	return s.encryptPayload(credentialExport{Credentials: creds})
}

// ImportCredentials decrypts the blob and upserts credentials.
// Passwords in the blob are already encrypted with the same crypto key.
func (s *ExportImportService) ImportCredentials(ctx context.Context, clientPrefix, encryptedBlob string) (int, error) {
	var payload credentialExport
	if err := s.decryptPayload(encryptedBlob, &payload); err != nil {
		return 0, fmt.Errorf("decrypt credential import: %w", err)
	}

	sch := s.schema(clientPrefix)
	imported := 0

	for i := range payload.Credentials {
		c := &payload.Credentials[i]
		c.ClientPrefix = clientPrefix // override to destination tenant

		_, err := s.credentialRepo.GetByName(ctx, sch, clientPrefix, c.Name)
		if errors.Is(err, repository.ErrNotFound) {
			// Create — password is already encrypted.
			if err := s.credentialRepo.Create(ctx, sch, c); err != nil {
				s.logger.Error("import credential create failed", "credential", c.Name, "error", err)
				return imported, fmt.Errorf("import credential %q: %w", c.Name, err)
			}
		} else if err != nil {
			return imported, fmt.Errorf("import credential %q: lookup: %w", c.Name, err)
		} else {
			// Update — password stays encrypted.
			if err := s.credentialRepo.Update(ctx, sch, c); err != nil {
				s.logger.Error("import credential update failed", "credential", c.Name, "error", err)
				return imported, fmt.Errorf("import credential %q: %w", c.Name, err)
			}
		}
		imported++
	}

	s.logger.Info("credentials imported", "clientPrefix", clientPrefix, "count", imported)
	return imported, nil
}

// ---- Parameter export/import ------------------------------------------------

// ExportParameterItem exports a single parameter as an encrypted blob.
// The value is already encrypted at rest — it stays encrypted inside the blob.
func (s *ExportImportService) ExportParameterItem(ctx context.Context, clientPrefix, paramName string) (string, error) {
	sch := s.schema(clientPrefix)
	p, err := s.parameterRepo.GetByName(ctx, sch, clientPrefix, paramName)
	if err != nil {
		return "", err
	}
	return s.encryptPayload(parameterExport{Parameters: []domain.Parameter{*p}})
}

// ExportParameterAll exports all parameters for a tenant as an encrypted blob.
func (s *ExportImportService) ExportParameterAll(ctx context.Context, clientPrefix string) (string, error) {
	sch := s.schema(clientPrefix)
	params, err := s.parameterRepo.List(ctx, sch, clientPrefix)
	if err != nil {
		return "", err
	}
	return s.encryptPayload(parameterExport{Parameters: params})
}

// ImportParameters decrypts the blob and upserts parameters.
// Values in the blob are already encrypted with the same crypto key.
func (s *ExportImportService) ImportParameters(ctx context.Context, clientPrefix, encryptedBlob string) (int, error) {
	var payload parameterExport
	if err := s.decryptPayload(encryptedBlob, &payload); err != nil {
		return 0, fmt.Errorf("decrypt parameter import: %w", err)
	}

	sch := s.schema(clientPrefix)
	imported := 0

	for i := range payload.Parameters {
		p := &payload.Parameters[i]
		p.ClientPrefix = clientPrefix // override to destination tenant

		_, err := s.parameterRepo.GetByName(ctx, sch, clientPrefix, p.Name)
		if errors.Is(err, repository.ErrNotFound) {
			// Create — value is already encrypted.
			if err := s.parameterRepo.Create(ctx, sch, p); err != nil {
				s.logger.Error("import parameter create failed", "parameter", p.Name, "error", err)
				return imported, fmt.Errorf("import parameter %q: %w", p.Name, err)
			}
		} else if err != nil {
			return imported, fmt.Errorf("import parameter %q: lookup: %w", p.Name, err)
		} else {
			// Update — value stays encrypted.
			if err := s.parameterRepo.Update(ctx, sch, p); err != nil {
				s.logger.Error("import parameter update failed", "parameter", p.Name, "error", err)
				return imported, fmt.Errorf("import parameter %q: %w", p.Name, err)
			}
		}
		imported++
	}

	s.logger.Info("parameters imported", "clientPrefix", clientPrefix, "count", imported)
	return imported, nil
}

// ---- crypto helpers ---------------------------------------------------------

// encryptPayload JSON-encodes the value and encrypts it with AES-256-GCM.
func (s *ExportImportService) encryptPayload(v any) (string, error) {
	plaintext, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("marshal export payload: %w", err)
	}
	enc, err := crypto.Encrypt(string(plaintext), s.cryptoPasswd)
	if err != nil {
		return "", fmt.Errorf("encrypt export payload: %w", err)
	}
	return enc, nil
}

// decryptPayload decrypts the AES-256-GCM blob and JSON-decodes into dst.
func (s *ExportImportService) decryptPayload(blob string, dst any) error {
	plaintext, err := crypto.Decrypt(blob, s.cryptoPasswd)
	if err != nil {
		return fmt.Errorf("decrypt import payload: %w", err)
	}
	if err := json.Unmarshal([]byte(plaintext), dst); err != nil {
		return fmt.Errorf("unmarshal import payload: %w", err)
	}
	return nil
}
