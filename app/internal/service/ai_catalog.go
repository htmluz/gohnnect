package service

import (
	"context"
	"log/slog"

	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/events"
	"gohnnect.internal/gohnnect/internal/repository"
)

// AICatalogService handles business logic for the AI configuration catalog.
type AICatalogService struct {
	repo          *repository.AICatalogRepo
	emitter       *events.Emitter
	defaultSchema string
	logger        *slog.Logger
}

// NewAICatalogService creates an AICatalogService.
func NewAICatalogService(
	repo *repository.AICatalogRepo,
	emitter *events.Emitter,
	defaultSchema string,
	logger *slog.Logger,
) *AICatalogService {
	return &AICatalogService{
		repo:          repo,
		emitter:       emitter,
		defaultSchema: defaultSchema,
		logger:        logger,
	}
}

func (s *AICatalogService) schema(clientPrefix string) string {
	if s.defaultSchema != "" {
		return s.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// Create inserts a new AI catalog entry.
func (s *AICatalogService) Create(ctx context.Context, a *domain.AIConfig) error {
	if err := s.repo.Create(ctx, s.schema(a.ClientPrefix), a); err != nil {
		return err
	}
	s.emitter.Emit(a.ClientPrefix, "AIConfig", a.Name, a.LastModifiedBy, "create")
	return nil
}

// GetByID returns an AI config by its numeric ID.
func (s *AICatalogService) GetByID(ctx context.Context, clientPrefix string, id int64) (*domain.AIConfig, error) {
	return s.repo.GetByID(ctx, s.schema(clientPrefix), id)
}

// GetByHashKey returns an AI config by its hash key.
func (s *AICatalogService) GetByHashKey(ctx context.Context, clientPrefix, hashKey string) (*domain.AIConfig, error) {
	return s.repo.GetByHashKey(ctx, s.schema(clientPrefix), clientPrefix, hashKey)
}

// List returns all AI catalog entries for a client.
func (s *AICatalogService) List(ctx context.Context, clientPrefix string) ([]domain.AIConfig, error) {
	items, err := s.repo.List(ctx, s.schema(clientPrefix), clientPrefix)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.AIConfig{}
	}
	return items, nil
}

// Update replaces mutable fields on an AI catalog entry.
func (s *AICatalogService) Update(ctx context.Context, a *domain.AIConfig) error {
	if err := s.repo.Update(ctx, s.schema(a.ClientPrefix), a); err != nil {
		return err
	}
	s.emitter.Emit(a.ClientPrefix, "AIConfig", a.Name, a.LastModifiedBy, "update")
	return nil
}

// Delete removes an AI catalog entry.
func (s *AICatalogService) Delete(ctx context.Context, clientPrefix string, id int64, username string) error {
	if err := s.repo.Delete(ctx, s.schema(clientPrefix), id, clientPrefix); err != nil {
		return err
	}
	s.emitter.Emit(clientPrefix, "AIConfig", "", username, "delete")
	return nil
}
