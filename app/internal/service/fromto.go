package service

import (
	"context"
	"log/slog"

	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/events"
	"gohnnect.internal/gohnnect/internal/repository"
)

// FromToService handles business logic for from-to mappings.
type FromToService struct {
	repo          *repository.FromToRepo
	emitter       *events.Emitter
	defaultSchema string
	logger        *slog.Logger
}

// NewFromToService creates a FromToService.
func NewFromToService(
	repo *repository.FromToRepo,
	emitter *events.Emitter,
	defaultSchema string,
	logger *slog.Logger,
) *FromToService {
	return &FromToService{
		repo:          repo,
		emitter:       emitter,
		defaultSchema: defaultSchema,
		logger:        logger,
	}
}

func (s *FromToService) schema(clientPrefix string) string {
	if s.defaultSchema != "" {
		return s.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// Create inserts a new from-to mapping.
func (s *FromToService) Create(ctx context.Context, ft *domain.FromTo) error {
	if err := s.repo.Create(ctx, s.schema(ft.ClientPrefix), ft); err != nil {
		return err
	}
	s.emitter.Emit(ft.ClientPrefix, "FromTo", ft.Collection+":"+ft.From, ft.LastModifiedBy, "create")
	return nil
}

// Get retrieves a single from-to entry.
func (s *FromToService) Get(ctx context.Context, clientPrefix, collection, from string) (*domain.FromTo, error) {
	return s.repo.GetByFromAndCollection(ctx, s.schema(clientPrefix), clientPrefix, collection, from)
}

// ListByCollection returns all mappings for a collection.
func (s *FromToService) ListByCollection(ctx context.Context, clientPrefix, collection string) ([]domain.FromTo, error) {
	items, err := s.repo.ListByCollection(ctx, s.schema(clientPrefix), clientPrefix, collection)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []domain.FromTo{}
	}
	return items, nil
}

// Update replaces the `to` value of a mapping.
func (s *FromToService) Update(ctx context.Context, ft *domain.FromTo) error {
	if err := s.repo.Update(ctx, s.schema(ft.ClientPrefix), ft); err != nil {
		return err
	}
	s.emitter.Emit(ft.ClientPrefix, "FromTo", ft.Collection+":"+ft.From, ft.LastModifiedBy, "update")
	return nil
}

// Delete removes a from-to mapping.
func (s *FromToService) Delete(ctx context.Context, clientPrefix, collection, from, username string) error {
	if err := s.repo.Delete(ctx, s.schema(clientPrefix), clientPrefix, collection, from); err != nil {
		return err
	}
	s.emitter.Emit(clientPrefix, "FromTo", collection+":"+from, username, "delete")
	return nil
}
