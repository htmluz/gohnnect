package service

import (
	"context"
	"fmt"
	"log/slog"

	"gohnnect.internal/gohnnect/internal/crypto"
	"gohnnect.internal/gohnnect/internal/db"
	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/events"
	"gohnnect.internal/gohnnect/internal/repository"
)

// CrudDatabaseService handles business logic for external database configurations.
type CrudDatabaseService struct {
	repo          *repository.CrudDatabaseRepo
	credRepo      *repository.CredentialRepo
	emitter       *events.Emitter
	cryptoPasswd  string
	defaultSchema string
	logger        *slog.Logger
}

// NewCrudDatabaseService creates a CrudDatabaseService.
func NewCrudDatabaseService(
	repo *repository.CrudDatabaseRepo,
	credRepo *repository.CredentialRepo,
	emitter *events.Emitter,
	cryptoPasswd string,
	defaultSchema string,
	logger *slog.Logger,
) *CrudDatabaseService {
	return &CrudDatabaseService{
		repo:          repo,
		credRepo:      credRepo,
		emitter:       emitter,
		cryptoPasswd:  cryptoPasswd,
		defaultSchema: defaultSchema,
		logger:        logger,
	}
}

func (s *CrudDatabaseService) schema(clientPrefix string) string {
	if s.defaultSchema != "" {
		return s.defaultSchema
	}
	return db.SchemaFromClientPrefix(clientPrefix)
}

// Create encrypts the URL and stores a new database configuration.
func (s *CrudDatabaseService) Create(ctx context.Context, d *domain.DatabaseConfig) error {
	if d.Tenant == "" {
		return fmt.Errorf("tenant is required")
	}
	if !domain.IsValidDriverClassname(string(d.Classname)) {
		return fmt.Errorf("invalid classname: %s", d.Classname)
	}
	if d.URLConnection == "" {
		return fmt.Errorf("urlConnection is required")
	}
	if d.CredentialName == "" {
		return fmt.Errorf("credentialName is required")
	}
	if d.Active == "" {
		d.Active = domain.ActiveStatusYes
	}

	enc, err := crypto.Encrypt(d.URLConnection, s.cryptoPasswd)
	if err != nil {
		return fmt.Errorf("encrypt urlConnection: %w", err)
	}
	d.URLConnection = enc

	if err := s.repo.Create(ctx, s.schema(d.ClientPrefix), d); err != nil {
		return err
	}
	s.emitter.Emit(d.ClientPrefix, "CrudDatabase", d.Tenant, d.LastModifiedBy, "create")
	return nil
}

// GetForAPI returns a database configuration with the URL blanked (safe for API).
func (s *CrudDatabaseService) GetForAPI(ctx context.Context, clientPrefix, tenant string) (*domain.DatabaseConfig, error) {
	d, err := s.repo.GetByTenant(ctx, s.schema(clientPrefix), clientPrefix, tenant)
	if err != nil {
		return nil, err
	}
	d.URLConnection = "" // never expose encrypted URL in API responses
	return d, nil
}

// GetForInternal returns a database configuration with the URL decrypted.
func (s *CrudDatabaseService) GetForInternal(ctx context.Context, clientPrefix, tenant string) (*domain.DatabaseConfig, error) {
	d, err := s.repo.GetByTenant(ctx, s.schema(clientPrefix), clientPrefix, tenant)
	if err != nil {
		return nil, err
	}
	plain, err := crypto.Decrypt(d.URLConnection, s.cryptoPasswd)
	if err != nil {
		return nil, fmt.Errorf("decrypt urlConnection: %w", err)
	}
	d.URLConnection = plain
	return d, nil
}

// List returns all database configurations with URLs blanked.
func (s *CrudDatabaseService) List(ctx context.Context, clientPrefix string) ([]domain.DatabaseConfig, error) {
	configs, err := s.repo.List(ctx, s.schema(clientPrefix), clientPrefix)
	if err != nil {
		return nil, err
	}
	for i := range configs {
		configs[i].URLConnection = ""
	}
	return configs, nil
}

// Update re-encrypts the URL and saves.
func (s *CrudDatabaseService) Update(ctx context.Context, d *domain.DatabaseConfig) error {
	if !domain.IsValidDriverClassname(string(d.Classname)) {
		return fmt.Errorf("invalid classname: %s", d.Classname)
	}

	if d.URLConnection != "" {
		enc, err := crypto.Encrypt(d.URLConnection, s.cryptoPasswd)
		if err != nil {
			return fmt.Errorf("encrypt urlConnection: %w", err)
		}
		d.URLConnection = enc
	} else {
		// Preserve existing encrypted URL.
		existing, err := s.repo.GetByTenant(ctx, s.schema(d.ClientPrefix), d.ClientPrefix, d.Tenant)
		if err != nil {
			return err
		}
		d.URLConnection = existing.URLConnection
	}

	if err := s.repo.Update(ctx, s.schema(d.ClientPrefix), d); err != nil {
		return err
	}
	s.emitter.Emit(d.ClientPrefix, "CrudDatabase", d.Tenant, d.LastModifiedBy, "update")
	return nil
}

// Delete removes a database configuration.
func (s *CrudDatabaseService) Delete(ctx context.Context, clientPrefix, tenant, username string) error {
	if err := s.repo.Delete(ctx, s.schema(clientPrefix), clientPrefix, tenant); err != nil {
		return err
	}
	s.emitter.Emit(clientPrefix, "CrudDatabase", tenant, username, "delete")
	return nil
}

// TestConnection tests connectivity to an external database given a DatabaseConfig.
// The urlConnection in the provided config is expected to be plaintext (not encrypted).
func (s *CrudDatabaseService) TestConnection(ctx context.Context, clientPrefix string, d *domain.DatabaseConfig) error {
	// Resolve credential for the database connection.
	cred, err := s.credRepo.GetByName(ctx, s.schema(clientPrefix), clientPrefix, d.CredentialName)
	if err != nil {
		return fmt.Errorf("credential %q: %w", d.CredentialName, err)
	}

	password, err := crypto.Decrypt(cred.Password, s.cryptoPasswd)
	if err != nil {
		return fmt.Errorf("decrypt credential password: %w", err)
	}

	connMgr := NewExternalDBConnector()
	conn, err := connMgr.Connect(ctx, string(d.Classname), d.URLConnection, cred.Username, password)
	if err != nil {
		return fmt.Errorf("connection failed: %w", err)
	}
	defer conn.Close(ctx)

	return conn.Ping(ctx)
}

// Classnames returns the list of supported driver classnames.
func (s *CrudDatabaseService) Classnames() []string {
	result := make([]string, len(domain.ValidDriverClassnames))
	for i, c := range domain.ValidDriverClassnames {
		result[i] = string(c)
	}
	return result
}
