// Package scheduler provides the JOB workflow scheduler.
// It ticks every 5 seconds, claims due job_schedule rows, enqueues executions,
// and computes the next run time via robfig/cron/v3.
package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"

	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/repository"
)

const tickInterval = 5 * time.Second

// Scheduler ticks every 5 seconds and enqueues due JOB workflows.
type Scheduler struct {
	scheduleRepo  *repository.ScheduleRepo
	clientRepo    *repository.ClientRepo
	queueRepo     *repository.QueueRepo
	defaultSchema string
	logger        *slog.Logger
}

// New creates a Scheduler.
func New(
	scheduleRepo *repository.ScheduleRepo,
	clientRepo *repository.ClientRepo,
	queueRepo *repository.QueueRepo,
	defaultSchema string,
	logger *slog.Logger,
) *Scheduler {
	return &Scheduler{
		scheduleRepo:  scheduleRepo,
		clientRepo:    clientRepo,
		queueRepo:     queueRepo,
		defaultSchema: defaultSchema,
		logger:        logger,
	}
}

// Run starts the scheduler loop. Blocks until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()

	s.logger.Info("job scheduler started")
	for {
		select {
		case <-ctx.Done():
			s.logger.Info("job scheduler stopping")
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

// tick claims all due schedules within a single DB transaction and enqueues them.
func (s *Scheduler) tick(ctx context.Context) {
	schema := s.resolveSchema("")

	// ClaimDue uses SELECT FOR UPDATE SKIP LOCKED — safe for multiple scheduler replicas.
	schedules, err := s.scheduleRepo.ClaimDue(ctx, schema)
	if err != nil {
		s.logger.Warn("scheduler.tick: claim due failed", "error", err)
		return
	}

	for _, sched := range schedules {
		s.process(ctx, schema, sched)
	}
}

// process handles one due schedule row.
func (s *Scheduler) process(ctx context.Context, schema string, sched domain.JobSchedule) {
	clientSchema := s.resolveSchema(sched.ClientPrefix)

	// Verify the client is eligible for scheduling.
	eligible, err := s.clientRepo.IsEligibleForScheduling(ctx, clientSchema, sched.ClientPrefix)
	if err != nil || !eligible {
		s.logger.Debug("scheduler: client not eligible, skipping",
			"client", sched.ClientPrefix, "workflow", sched.WorkflowName)
		// Advance next_run_at so we don't spin on an ineligible tenant.
		_ = s.advanceNextRun(ctx, schema, sched)
		return
	}

	// Enqueue the workflow execution.
	item := &domain.ExecutionQueueItem{
		ClientPrefix:    sched.ClientPrefix,
		WorkflowName:    sched.WorkflowName,
		IntegrationType: domain.IntegrationTypeJOB,
		PoolName:        sched.PoolName,
		MaxAttempts:     1,
	}
	if err := s.queueRepo.Enqueue(ctx, clientSchema, item); err != nil {
		s.logger.Warn("scheduler: enqueue failed",
			"client", sched.ClientPrefix, "workflow", sched.WorkflowName, "error", err)
	}

	// Compute and persist the next run time.
	_ = s.advanceNextRun(ctx, schema, sched)
}

// advanceNextRun computes the next cron fire time and updates the schedule row.
func (s *Scheduler) advanceNextRun(ctx context.Context, schema string, sched domain.JobSchedule) error {
	nextRun, err := computeNextRun(sched.CronExpression)
	if err != nil {
		s.logger.Warn("scheduler: invalid cron expression",
			"client", sched.ClientPrefix, "workflow", sched.WorkflowName,
			"expr", sched.CronExpression, "error", err)
		return err
	}

	now := time.Now().UTC()
	return s.scheduleRepo.UpdateNextRun(ctx, schema, sched.ID, nextRun, now)
}

// computeNextRun parses a cron expression (6-field or 5-field) and returns
// the next fire time after now.
func computeNextRun(expr string) (time.Time, error) {
	// Try 6-field (with seconds) first.
	parser6 := cron.NewParser(cron.Second | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	if sched, err := parser6.Parse(expr); err == nil {
		return sched.Next(time.Now()), nil
	}

	// Fall back to standard 5-field.
	parser5 := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	sched, err := parser5.Parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	return sched.Next(time.Now()), nil
}

// resolveSchema derives the DB schema for a clientPrefix.
func (s *Scheduler) resolveSchema(clientPrefix string) string {
	if s.defaultSchema != "" {
		return s.defaultSchema
	}
	if clientPrefix == "" {
		return "public"
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}
