// Package service contains the business logic layer.
// Services are free of HTTP concerns and are called by handlers.
// Each service is constructed with its repo dependencies.
package service

import (
	"context"
	"crypto/md5" //nolint:gosec
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"

	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/events"
	"gohnnect.internal/gohnnect/internal/executor"
	"gohnnect.internal/gohnnect/internal/repository"
)

// WorkflowService handles the business logic for workflow operations.
type WorkflowService struct {
	repo          *repository.WorkflowRepo
	schedRepo     *repository.ScheduleRepo
	emitter       *events.Emitter
	applyNow      bool // SCHEDULE_APPLY_NOW env flag
	defaultSchema string
	logger        *slog.Logger
}

// NewWorkflowService creates a WorkflowService.
func NewWorkflowService(
	repo *repository.WorkflowRepo,
	schedRepo *repository.ScheduleRepo,
	emitter *events.Emitter,
	applyNow bool,
	defaultSchema string,
	logger *slog.Logger,
) *WorkflowService {
	return &WorkflowService{
		repo:          repo,
		schedRepo:     schedRepo,
		emitter:       emitter,
		applyNow:      applyNow,
		defaultSchema: defaultSchema,
		logger:        logger,
	}
}

func (s *WorkflowService) schema(clientPrefix string) string {
	if s.defaultSchema != "" {
		return s.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// SchemaFor returns the resolved schema name for a given clientPrefix.
// Handlers use this to pass the schema directly to repository calls.
func (s *WorkflowService) SchemaFor(clientPrefix string) string {
	return s.schema(clientPrefix)
}

// Create creates a new workflow in both staging and main.
func (s *WorkflowService) Create(ctx context.Context, w *domain.WorkflowStaging, username string) error {
	if err := compileWorkflow(w.StarterAction); err != nil {
		return err
	}
	w.LastModifiedBy = username
	if err := s.repo.Create(ctx, s.schema(w.ClientPrefix), w); err != nil {
		return err
	}

	// If JOB and SCHEDULE_APPLY_NOW, immediately upsert a schedule.
	if s.applyNow && w.IntegrationType == domain.IntegrationTypeJOB {
		if err := s.upsertSchedule(ctx, w); err != nil {
			s.logger.Warn("service.workflow.Create: upsert schedule failed", "error", err)
		}
	}

	s.emitter.Emit(w.ClientPrefix, "Workflow", w.WorkflowName, username, "create")
	return nil
}

// Save writes only to staging.
func (s *WorkflowService) Save(ctx context.Context, w *domain.WorkflowStaging, username string) error {
	if err := compileWorkflow(w.StarterAction); err != nil {
		return err
	}
	w.LastModifiedBy = username
	if err := s.repo.SaveStaging(ctx, s.schema(w.ClientPrefix), w); err != nil {
		return err
	}

	if s.applyNow {
		if err := s.ApplyToMain(ctx, w.ClientPrefix, w.WorkflowName, username); err != nil {
			s.logger.Warn("service.workflow.Save: apply-now failed", "error", err)
		}
	}

	s.emitter.Emit(w.ClientPrefix, "Workflow", w.WorkflowName, username, "update")
	return nil
}

// GetStaging returns the staging version of a workflow.
func (s *WorkflowService) GetStaging(ctx context.Context, clientPrefix, workflowName string) (*domain.WorkflowStaging, error) {
	return s.repo.GetStaging(ctx, s.schema(clientPrefix), clientPrefix, workflowName)
}

// GetMain returns the live/main version of a workflow.
func (s *WorkflowService) GetMain(ctx context.Context, clientPrefix, workflowName string) (*domain.Workflow, error) {
	return s.repo.GetByName(ctx, s.schema(clientPrefix), clientPrefix, workflowName)
}

// List returns all live workflows for a client.
func (s *WorkflowService) List(ctx context.Context, clientPrefix string) ([]domain.Workflow, error) {
	return s.repo.ListByClient(ctx, s.schema(clientPrefix), clientPrefix)
}

// ApplyToMain promotes staging to main, archives old main to historic.
func (s *WorkflowService) ApplyToMain(ctx context.Context, clientPrefix, workflowName, username string) error {
	if err := s.repo.ApplyToMain(ctx, s.schema(clientPrefix), clientPrefix, workflowName); err != nil {
		return err
	}

	// If it's a JOB workflow, upsert the schedule.
	staging, err := s.repo.GetStaging(ctx, s.schema(clientPrefix), clientPrefix, workflowName)
	if err == nil && staging.IntegrationType == domain.IntegrationTypeJOB {
		if err := s.upsertSchedule(ctx, staging); err != nil {
			s.logger.Warn("service.workflow.ApplyToMain: upsert schedule failed", "error", err)
		}
	}

	s.emitter.Emit(clientPrefix, "Workflow", workflowName, username, "update")
	return nil
}

// Delete removes a workflow and deactivates its schedule.
func (s *WorkflowService) Delete(ctx context.Context, clientPrefix, workflowName, username string) error {
	if err := s.repo.Delete(ctx, s.schema(clientPrefix), clientPrefix, workflowName); err != nil {
		return err
	}
	// Deactivate any associated schedule.
	if err := s.schedRepo.Deactivate(ctx, s.schema(clientPrefix), clientPrefix, workflowName); err != nil {
		s.logger.Warn("service.workflow.Delete: deactivate schedule failed", "error", err)
	}
	s.emitter.Emit(clientPrefix, "Workflow", workflowName, username, "delete")
	return nil
}

// RollbackStaging loads a historic version and writes it back to staging.
func (s *WorkflowService) RollbackStaging(ctx context.Context, clientPrefix, workflowName, versionID string) error {
	return s.repo.RollbackStaging(ctx, s.schema(clientPrefix), clientPrefix, workflowName, versionID)
}

// DiffBodyVsStaging returns the MD5 hash of the provided body and the current staging definition.
// The caller can compare them to detect whether the body differs from what is stored in staging.
func (s *WorkflowService) DiffBodyVsStaging(ctx context.Context, clientPrefix, workflowName string, body *domain.WorkflowStaging) (bodyHash, stagingHash string, err error) {
	staging, err := s.repo.GetStaging(ctx, s.schema(clientPrefix), clientPrefix, workflowName)
	if err != nil {
		return "", "", err
	}

	bh := definitionHashFromStaging(body)
	sh := definitionHashFromStaging(staging)
	return fmt.Sprintf("%x", bh), fmt.Sprintf("%x", sh), nil
}

// DiffStagingVsMain returns the MD5 hashes of staging and main definitions.
// If they match, it returns the same hash for both.
// Both sides are normalised to WorkflowDefinition so the comparison is
// field-for-field identical, excluding timestamps and operational columns.
func (s *WorkflowService) DiffStagingVsMain(ctx context.Context, clientPrefix, workflowName string) (stagingHash, mainHash string, err error) {
	staging, err := s.repo.GetStaging(ctx, s.schema(clientPrefix), clientPrefix, workflowName)
	if err != nil {
		return "", "", err
	}
	main, err := s.repo.GetByName(ctx, s.schema(clientPrefix), clientPrefix, workflowName)
	if err != nil {
		return "", "", err
	}

	sh := definitionHashFromStaging(staging)
	mh := definitionHashFromMain(main)
	return fmt.Sprintf("%x", sh), fmt.Sprintf("%x", mh), nil
}

// upsertSchedule inserts or updates a job_schedule row from a WorkflowStaging.
func (s *WorkflowService) upsertSchedule(ctx context.Context, w *domain.WorkflowStaging) error {
	if w.IntegrationType != domain.IntegrationTypeJOB {
		return nil
	}

	// Parse the cron expression from StarterAction.
	cronExpr, err := extractCronExpression(w.StarterAction)
	if err != nil || cronExpr == "" {
		return fmt.Errorf("upsertSchedule: no valid cron expression in starter action: %w", err)
	}

	// Compute next run.
	parser := cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	sched, err := parser.Parse(cronExpr)
	if err != nil {
		// Try standard 5-field cron (no seconds).
		parser2 := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
		sched, err = parser2.Parse(cronExpr)
		if err != nil {
			return fmt.Errorf("upsertSchedule: invalid cron expression %q: %w", cronExpr, err)
		}
	}
	nextRun := sched.Next(time.Now())

	poolName := w.RoutingKey
	if poolName == "" {
		poolName = domain.DefaultRoutingKey
	}
	timeout := w.Timeout
	if timeout <= 0 {
		timeout = domain.DefaultTimeout
	}
	multithread := w.Multithread
	if multithread < 1 {
		multithread = 1
	}

	js := &domain.JobSchedule{
		ClientPrefix:   w.ClientPrefix,
		WorkflowName:   w.WorkflowName,
		CronExpression: cronExpr,
		PoolName:       poolName,
		Timeout:        timeout,
		Multithread:    multithread,
		Active:         w.Active == domain.ActiveStatusYes,
		NextRunAt:      &nextRun,
	}
	return s.schedRepo.Upsert(ctx, s.schema(w.ClientPrefix), js)
}

// extractCronExpression reads the cron_expression field from the StarterAction JSON.
func extractCronExpression(starterAction []byte) (string, error) {
	if len(starterAction) == 0 {
		return "", nil
	}
	var m map[string]any
	if err := json.Unmarshal(starterAction, &m); err != nil {
		return "", err
	}
	if v, ok := m["cronExpression"].(string); ok {
		return v, nil
	}
	return "", nil
}

// toDefinitionFromStaging normalises a WorkflowStaging to a WorkflowDefinition so that
// staging and main can be compared field-for-field with identical JSON output.
func toDefinitionFromStaging(w *domain.WorkflowStaging) domain.WorkflowDefinition {
	return domain.WorkflowDefinition{
		WorkflowName:        w.WorkflowName,
		ClientPrefix:        w.ClientPrefix,
		IntegrationType:     w.IntegrationType,
		StarterAction:       w.StarterAction,
		URLReintegrate:      w.URLReintegrate,
		Active:              w.Active,
		WorkflowDescription: w.WorkflowDescription,
		RoutingKey:          w.RoutingKey,
		Timeout:             w.Timeout,
		Multithread:         w.Multithread,
	}
}

func toDefinitionFromMain(w *domain.Workflow) domain.WorkflowDefinition {
	return domain.WorkflowDefinition{
		WorkflowName:        w.WorkflowName,
		ClientPrefix:        w.ClientPrefix,
		IntegrationType:     w.IntegrationType,
		StarterAction:       w.StarterAction,
		URLReintegrate:      w.URLReintegrate,
		Active:              w.Active,
		WorkflowDescription: w.WorkflowDescription,
		RoutingKey:          w.RoutingKey,
		Timeout:             w.Timeout,
		Multithread:         w.Multithread,
	}
}

// definitionHashFromStaging normalises staging to WorkflowDefinition and hashes.
func definitionHashFromStaging(w *domain.WorkflowStaging) [16]byte {
	def := toDefinitionFromStaging(w)
	b, _ := json.Marshal(def)
	return md5.Sum(b) //nolint:gosec
}

// definitionHashFromMain normalises main to WorkflowDefinition and hashes.
func definitionHashFromMain(w *domain.Workflow) [16]byte {
	def := toDefinitionFromMain(w)
	b, _ := json.Marshal(def)
	return md5.Sum(b) //nolint:gosec
}

// CompileStaging parses and compiles a workflow's action chain, returning any
// compile messages. This is the backing logic for the POST /workflows/compile endpoint.
func (s *WorkflowService) CompileStaging(starterAction json.RawMessage) []domain.CompileMessage {
	head, err := executor.ParseActionChain(starterAction)
	if err != nil {
		return []domain.CompileMessage{{
			Severity: domain.CompileSeverityCritical,
			Message:  fmt.Sprintf("failed to parse starterAction: %v", err),
		}}
	}
	msgs := executor.Compile(head)
	if msgs == nil {
		msgs = []domain.CompileMessage{}
	}
	return msgs
}

// compileWorkflow is an internal helper that runs compile validation before saving.
// It returns an error if any CRITICAL message is present.
func compileWorkflow(starterAction json.RawMessage) error {
	head, err := executor.ParseActionChain(starterAction)
	if err != nil {
		return fmt.Errorf("workflow: parse starterAction: %w", err)
	}
	msgs := executor.Compile(head)
	for _, m := range msgs {
		if m.Severity == domain.CompileSeverityCritical {
			return fmt.Errorf("workflow: compile critical: action %q: %s", m.ActionName, m.Message)
		}
	}
	return nil
}
