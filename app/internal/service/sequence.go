package service

import (
	"context"
	"log/slog"

	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/repository"
)

// SequenceService handles business logic for sequences.
type SequenceService struct {
	repo          *repository.SequenceRepo
	defaultSchema string
	logger        *slog.Logger
}

// NewSequenceService creates a SequenceService.
func NewSequenceService(
	repo *repository.SequenceRepo,
	defaultSchema string,
	logger *slog.Logger,
) *SequenceService {
	return &SequenceService{
		repo:          repo,
		defaultSchema: defaultSchema,
		logger:        logger,
	}
}

func (s *SequenceService) schema(clientPrefix string) string {
	if s.defaultSchema != "" {
		return s.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// Next atomically increments the sequence and returns the new value.
// If the sequence does not exist it is auto-created starting at 1.
func (s *SequenceService) Next(ctx context.Context, clientPrefix, identifier string) (int64, error) {
	return s.repo.GetNextValue(ctx, s.schema(clientPrefix), clientPrefix, identifier)
}

// Get returns the current sequence value without incrementing.
func (s *SequenceService) Get(ctx context.Context, clientPrefix, identifier string) (*domain.Sequence, error) {
	return s.repo.Get(ctx, s.schema(clientPrefix), clientPrefix, identifier)
}

// Reset sets the sequence to an explicit value.
func (s *SequenceService) Reset(ctx context.Context, clientPrefix, identifier string, value int64) error {
	return s.repo.Reset(ctx, s.schema(clientPrefix), clientPrefix, identifier, value)
}

// Delete removes a sequence.
func (s *SequenceService) Delete(ctx context.Context, clientPrefix, identifier string) error {
	return s.repo.Delete(ctx, s.schema(clientPrefix), clientPrefix, identifier)
}
