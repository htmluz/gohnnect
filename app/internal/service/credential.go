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

// CredentialService handles business logic for credentials.
type CredentialService struct {
	repo          *repository.CredentialRepo
	emitter       *events.Emitter
	cryptoPasswd  string
	defaultSchema string
	logger        *slog.Logger
}

// NewCredentialService creates a CredentialService.
func NewCredentialService(
	repo *repository.CredentialRepo,
	emitter *events.Emitter,
	cryptoPasswd string,
	defaultSchema string,
	logger *slog.Logger,
) *CredentialService {
	return &CredentialService{
		repo:          repo,
		emitter:       emitter,
		cryptoPasswd:  cryptoPasswd,
		defaultSchema: defaultSchema,
		logger:        logger,
	}
}

func (s *CredentialService) schema(clientPrefix string) string {
	if s.defaultSchema != "" {
		return s.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// Create encrypts the password and stores a new credential.
func (s *CredentialService) Create(ctx context.Context, c *domain.Credential) error {
	enc, err := crypto.Encrypt(c.Password, s.cryptoPasswd)
	if err != nil {
		return err
	}
	c.Password = enc
	if err := s.repo.Create(ctx, s.schema(c.ClientPrefix), c); err != nil {
		return err
	}
	s.emitter.Emit(c.ClientPrefix, "Credential", c.Name, c.LastModifiedBy, "create")
	return nil
}

// GetForInternal returns a credential with the password decrypted (for executor use).
func (s *CredentialService) GetForInternal(ctx context.Context, clientPrefix, name string) (*domain.Credential, error) {
	c, err := s.repo.GetByName(ctx, s.schema(clientPrefix), clientPrefix, name)
	if err != nil {
		return nil, err
	}
	plain, err := crypto.Decrypt(c.Password, s.cryptoPasswd)
	if err != nil {
		return nil, err
	}
	c.Password = plain
	return c, nil
}

// GetForAPI returns a credential with password blanked (safe for API responses).
func (s *CredentialService) GetForAPI(ctx context.Context, clientPrefix, name string) (*domain.Credential, error) {
	c, err := s.repo.GetByName(ctx, s.schema(clientPrefix), clientPrefix, name)
	if err != nil {
		return nil, err
	}
	c.Password = ""
	return c, nil
}

// List returns all credentials with passwords blanked.
func (s *CredentialService) List(ctx context.Context, clientPrefix string) ([]domain.Credential, error) {
	creds, err := s.repo.List(ctx, s.schema(clientPrefix), clientPrefix)
	if err != nil {
		return nil, err
	}
	for i := range creds {
		creds[i].Password = ""
	}
	return creds, nil
}

// Update re-encrypts the password and saves.
func (s *CredentialService) Update(ctx context.Context, c *domain.Credential) error {
	if c.Password != "" {
		enc, err := crypto.Encrypt(c.Password, s.cryptoPasswd)
		if err != nil {
			return err
		}
		c.Password = enc
	} else {
		// Preserve existing password.
		existing, err := s.repo.GetByName(ctx, s.schema(c.ClientPrefix), c.ClientPrefix, c.Name)
		if err != nil {
			return err
		}
		c.Password = existing.Password
	}
	if err := s.repo.Update(ctx, s.schema(c.ClientPrefix), c); err != nil {
		return err
	}
	s.emitter.Emit(c.ClientPrefix, "Credential", c.Name, c.LastModifiedBy, "update")
	return nil
}

// Delete removes a credential.
func (s *CredentialService) Delete(ctx context.Context, clientPrefix, name, username string) error {
	if err := s.repo.Delete(ctx, s.schema(clientPrefix), clientPrefix, name); err != nil {
		return err
	}
	s.emitter.Emit(clientPrefix, "Credential", name, username, "delete")
	return nil
}
