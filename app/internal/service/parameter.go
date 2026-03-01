package service

import (
	"context"
	"log/slog"

	"gohnnect.internal/gohnnect/internal/crypto"
	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/events"
	"gohnnect.internal/gohnnect/internal/repository"
)

// ParameterService handles business logic for parameters.
type ParameterService struct {
	repo          *repository.ParameterRepo
	emitter       *events.Emitter
	cryptoPasswd  string
	defaultSchema string
	logger        *slog.Logger
}

// NewParameterService creates a ParameterService.
func NewParameterService(
	repo *repository.ParameterRepo,
	emitter *events.Emitter,
	cryptoPasswd string,
	defaultSchema string,
	logger *slog.Logger,
) *ParameterService {
	return &ParameterService{
		repo:          repo,
		emitter:       emitter,
		cryptoPasswd:  cryptoPasswd,
		defaultSchema: defaultSchema,
		logger:        logger,
	}
}

func (s *ParameterService) schema(clientPrefix string) string {
	if s.defaultSchema != "" {
		return s.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// Create encrypts the value and stores the parameter.
func (s *ParameterService) Create(ctx context.Context, p *domain.Parameter) error {
	enc, err := crypto.Encrypt(p.Value, s.cryptoPasswd)
	if err != nil {
		return err
	}
	p.Value = enc
	if err := s.repo.Create(ctx, s.schema(p.ClientPrefix), p); err != nil {
		return err
	}
	s.emitter.Emit(p.ClientPrefix, "Parameter", p.Name, p.LastModifiedBy, "create")
	return nil
}

// GetDecrypted returns a parameter with its value decrypted (for internal/executor use).
func (s *ParameterService) GetDecrypted(ctx context.Context, clientPrefix, name string) (*domain.Parameter, error) {
	p, err := s.repo.GetByName(ctx, s.schema(clientPrefix), clientPrefix, name)
	if err != nil {
		return nil, err
	}
	plain, err := crypto.Decrypt(p.Value, s.cryptoPasswd)
	if err != nil {
		return nil, err
	}
	p.Value = plain
	return p, nil
}

// GetForAPI returns a parameter with value blanked.
func (s *ParameterService) GetForAPI(ctx context.Context, clientPrefix, name string) (*domain.Parameter, error) {
	p, err := s.repo.GetByName(ctx, s.schema(clientPrefix), clientPrefix, name)
	if err != nil {
		return nil, err
	}
	p.Value = ""
	return p, nil
}

// List returns all parameters with values blanked.
func (s *ParameterService) List(ctx context.Context, clientPrefix string) ([]domain.Parameter, error) {
	params, err := s.repo.List(ctx, s.schema(clientPrefix), clientPrefix)
	if err != nil {
		return nil, err
	}
	for i := range params {
		params[i].Value = ""
	}
	return params, nil
}

// Update re-encrypts the value and saves.
func (s *ParameterService) Update(ctx context.Context, p *domain.Parameter) error {
	if p.Value != "" {
		enc, err := crypto.Encrypt(p.Value, s.cryptoPasswd)
		if err != nil {
			return err
		}
		p.Value = enc
	} else {
		existing, err := s.repo.GetByName(ctx, s.schema(p.ClientPrefix), p.ClientPrefix, p.Name)
		if err != nil {
			return err
		}
		p.Value = existing.Value
	}
	if err := s.repo.Update(ctx, s.schema(p.ClientPrefix), p); err != nil {
		return err
	}
	s.emitter.Emit(p.ClientPrefix, "Parameter", p.Name, p.LastModifiedBy, "update")
	return nil
}

// Delete removes a parameter.
func (s *ParameterService) Delete(ctx context.Context, clientPrefix, name, username string) error {
	if err := s.repo.Delete(ctx, s.schema(clientPrefix), clientPrefix, name); err != nil {
		return err
	}
	s.emitter.Emit(clientPrefix, "Parameter", name, username, "delete")
	return nil
}
