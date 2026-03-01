package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"gohnnect.internal/gohnnect/internal/executor"
)

// getNextValueFromSequenceAction atomically increments a named sequence and returns the new value.
type getNextValueFromSequenceAction struct {
	deps *Deps
}

func (a *getNextValueFromSequenceAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SequenceIdentifier string `json:"sequenceIdentifier"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("GetNextValueFromSequenceAction: bad config: %w", err)
	}
	if cfg.SequenceIdentifier == "" {
		return nil, fmt.Errorf("GetNextValueFromSequenceAction: sequenceIdentifier is required")
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	val, err := a.deps.SequenceRepo.GetNextValue(ctx, schema, cp, cfg.SequenceIdentifier)
	if err != nil {
		return nil, fmt.Errorf("GetNextValueFromSequenceAction: %w", err)
	}

	// Java returns String, so convert int64 → string.
	return strconv.FormatInt(val, 10), nil
}

// registerSequence registers sequence-related actions.
func registerSequence(r *executor.ActionRegistry, deps *Deps) {
	r.Register(ActionPrefix+"GetNextValueFromSequenceAction", &getNextValueFromSequenceAction{deps: deps})
}
