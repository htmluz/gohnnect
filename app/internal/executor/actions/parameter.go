package actions

import (
	"context"
	"encoding/json"
	"fmt"

	"gohnnect.internal/gohnnect/internal/crypto"
	"gohnnect.internal/gohnnect/internal/executor"
)

// parameterAction retrieves a single encrypted parameter, decrypts it, and returns the plaintext.
type parameterAction struct {
	deps *Deps
}

func (a *parameterAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ParameterName string `json:"parameterName"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("ParameterAction: bad config: %w", err)
	}
	if cfg.ParameterName == "" {
		return nil, fmt.Errorf("ParameterAction: parameterName is required")
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	param, err := a.deps.ParameterRepo.GetByName(ctx, schema, cp, cfg.ParameterName)
	if err != nil {
		return nil, fmt.Errorf("ParameterAction: %w", err)
	}

	plaintext, err := crypto.Decrypt(param.Value, a.deps.CryptoPasswd)
	if err != nil {
		return nil, fmt.Errorf("ParameterAction: decrypt: %w", err)
	}

	return plaintext, nil
}

// parameterCollectionAction retrieves multiple parameters by alias→name mapping,
// decrypts each, and returns a map of alias→plaintext.
type parameterCollectionAction struct {
	deps *Deps
}

func (a *parameterCollectionAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		Parameters map[string]string `json:"parameters"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("ParameterCollectionAction: bad config: %w", err)
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	result := make(map[string]any, len(cfg.Parameters))

	for alias, paramName := range cfg.Parameters {
		param, err := a.deps.ParameterRepo.GetByName(ctx, schema, cp, paramName)
		if err != nil {
			// If not found, store nil for this alias (match Java behavior — missing param → null).
			result[alias] = nil
			continue
		}

		plaintext, err := crypto.Decrypt(param.Value, a.deps.CryptoPasswd)
		if err != nil {
			result[alias] = nil
			continue
		}

		result[alias] = plaintext
	}

	return result, nil
}

// registerParameter registers parameter-related actions.
func registerParameter(r *executor.ActionRegistry, deps *Deps) {
	r.Register(ActionPrefix+"ParameterAction", &parameterAction{deps: deps})
	r.Register(ActionPrefix+"ParameterCollectionAction", &parameterCollectionAction{deps: deps})
}
