package actions

import (
	"context"
	"encoding/json"

	"gohnnect.internal/gohnnect/internal/domain"
)

// Deps holds external dependencies that certain native actions need (repositories, crypto).
// Actions in categories like string ops, collections, date/time etc. don't need this,
// but Parameter, Sequence, FromTo, HTTP, and DB actions do.
type Deps struct {
	ParameterRepo  ParameterRepository
	SequenceRepo   SequenceRepository
	FromToRepo     FromToRepository
	CredentialRepo CredentialRepository
	DBConnector    DatabaseConnector
	CryptoPasswd   string
	DefaultSchema  string
}

// ParameterRepository is the subset of repository.ParameterRepo methods needed by actions.
type ParameterRepository interface {
	GetByName(ctx context.Context, schema, clientPrefix, name string) (*domain.Parameter, error)
}

// SequenceRepository is the subset of repository.SequenceRepo methods needed by actions.
type SequenceRepository interface {
	GetNextValue(ctx context.Context, schema, clientPrefix, identifier string) (int64, error)
}

// FromToRepository is the subset of repository.FromToRepo methods needed by actions.
type FromToRepository interface {
	GetByFromAndCollection(ctx context.Context, schema, clientPrefix, collection, from string) (*domain.FromTo, error)
	ListByCollection(ctx context.Context, schema, clientPrefix, collection string) ([]domain.FromTo, error)
	Create(ctx context.Context, schema string, ft *domain.FromTo) error
	Update(ctx context.Context, schema string, ft *domain.FromTo) error
	Delete(ctx context.Context, schema, clientPrefix, collection, from string) error
	GetByToAndCollection(ctx context.Context, schema, clientPrefix, collection, toValue string) (*domain.FromTo, error)
	ListFromByToAndCollection(ctx context.Context, schema, clientPrefix, collection, toValue string) ([]string, error)
}

// CredentialRepository is the subset of repository.CredentialRepo methods needed by HTTP actions.
type CredentialRepository interface {
	GetByName(ctx context.Context, schema, clientPrefix, name string) (*domain.Credential, error)
}

// clientPrefix extracts the tenant client prefix from the execution context.
func clientPrefix(execCtx map[string]any) string {
	if v, ok := execCtx["client"]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// schemaFor derives the DB schema for the given execution context.
// If deps has a DefaultSchema set, it uses that; otherwise derives from clientPrefix.
func schemaFor(deps *Deps, execCtx map[string]any) string {
	if deps.DefaultSchema != "" {
		return deps.DefaultSchema
	}
	return schemaFromClientPrefix(clientPrefix(execCtx))
}

// schemaFromClientPrefix is a local re-implementation to avoid import cycles with db package.
// Rules: strip from first '-', replace '.' with '_', lowercase.
func schemaFromClientPrefix(cp string) string {
	schema := cp
	for i, c := range schema {
		if c == '-' {
			schema = schema[:i]
			break
		}
	}
	result := make([]byte, 0, len(schema))
	for i := 0; i < len(schema); i++ {
		c := schema[i]
		if c == '.' {
			result = append(result, '_')
		} else if c >= 'A' && c <= 'Z' {
			result = append(result, c+32) // toLower
		} else {
			result = append(result, c)
		}
	}
	return string(result)
}

// parseConfig is a small helper that unmarshals JSON config into a target struct.
func parseConfig(raw json.RawMessage, v any) error {
	return json.Unmarshal(raw, v)
}
