package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/executor"
)

func registerFlowControl(r *executor.ActionRegistry) {
	r.Register(ActionPrefix+"LabelAction", &LabelAction{})
	r.Register(ActionPrefix+"CommentAction", &CommentAction{})
	r.Register(ActionPrefix+"FinalizeExecutionAction", &FinalizeExecutionAction{})
	r.Register(ActionPrefix+"ReturnValueAction", &ReturnValueAction{})
	r.Register(ActionPrefix+"GoToAction", &GoToAction{})
	r.Register(ActionPrefix+"NextForExecutionObjectAction", &NextForAction{})
	r.Register(ActionPrefix+"FinalizeForExecutionAction", &FinalizeForAction{})
	r.Register(ActionPrefix+"ReplaceValueInContextAction", &ReplaceValueInContextAction{})
	r.Register(ActionPrefix+"TryCatchAction", &TryCatchAction{})
	r.Register(ActionPrefix+"ForAction", &ForAction{})
	r.Register(ActionPrefix+"ForMapAction", &ForMapAction{})
}

// ---- LabelAction -----------------------------------------------------------
// No-op jump target. Returns its actionName as a string.

type LabelAction struct{}

func (a *LabelAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		ActionName string `json:"actionName"`
	}
	_ = json.Unmarshal(config, &cfg)
	return cfg.ActionName, nil
}

// ---- CommentAction ---------------------------------------------------------
// No-op annotation. Returns its actionDescription as a string.

type CommentAction struct{}

func (a *CommentAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		ActionDescription string `json:"actionDescription"`
	}
	_ = json.Unmarshal(config, &cfg)
	return cfg.ActionDescription, nil
}

// ---- FinalizeExecutionAction -----------------------------------------------
// Ends execution, optionally returning a value from context.
// Config: {"objectName": "someContextKey"} (optional)

type FinalizeExecutionAction struct{}

func (a *FinalizeExecutionAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ObjectName string `json:"objectName"`
	}
	_ = json.Unmarshal(config, &cfg)

	var value any
	if cfg.ObjectName != "" {
		value = resolveContextValue(cfg.ObjectName, execCtx)
	}
	return nil, &domain.ReturnSignal{Value: value}
}

// ---- ReturnValueAction -----------------------------------------------------
// Returns a value from context via ReturnSignal without stopping the chain
// (the chain walker handles it as a return).
// Config: {"objectName": "someContextKey"}

type ReturnValueAction struct{}

func (a *ReturnValueAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ObjectName string `json:"objectName"`
	}
	_ = json.Unmarshal(config, &cfg)

	value := resolveContextValue(cfg.ObjectName, execCtx)
	return nil, &domain.ReturnSignal{Value: value}
}

// ---- GoToAction ------------------------------------------------------------
// Jumps to a named action in the chain via GoToSignal.
// Config: {"sourceObject": "targetActionName"}

type GoToAction struct{}

func (a *GoToAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	if cfg.SourceObject == "" {
		return nil, fmt.Errorf("GoToAction: sourceObject (target action name) is required")
	}

	return nil, &domain.GoToSignal{
		Target:     cfg.SourceObject,
		LastReturn: execCtx["lastReturn"],
	}
}

// ---- NextForExecutionObjectAction ------------------------------------------
// Signals loop continue (ContinueSignal).

type NextForAction struct{}

func (a *NextForAction) Execute(_ context.Context, _ json.RawMessage, _ executor.ExecutionContext) (any, error) {
	return nil, &domain.ContinueSignal{}
}

// ---- FinalizeForExecutionAction --------------------------------------------
// Signals loop break (BreakSignal).

type FinalizeForAction struct{}

func (a *FinalizeForAction) Execute(_ context.Context, _ json.RawMessage, _ executor.ExecutionContext) (any, error) {
	return nil, &domain.BreakSignal{}
}

// ---- ReplaceValueInContextAction -------------------------------------------
// Copies a value from one context path to another.
// Config: {"targetPath": "destKey", "sourcePath": "srcKey"}

type ReplaceValueInContextAction struct{}

func (a *ReplaceValueInContextAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		TargetPath string `json:"targetPath"`
		SourcePath string `json:"sourcePath"`
	}
	_ = json.Unmarshal(config, &cfg)

	value := resolveContextValue(cfg.SourcePath, execCtx)

	// Set the value at the target path in the context.
	setContextValue(cfg.TargetPath, value, execCtx)

	return fmt.Sprintf("%v", value), nil
}

// ---- TryCatchAction --------------------------------------------------------
// Executes the alternativeAction sub-chain, catching any errors.
// On error, stores error info in context under "error_stacktrace" and continues.

type TryCatchAction struct {
	walker executor.ChainWalker
}

func (a *TryCatchAction) SetChainWalker(w executor.ChainWalker) { a.walker = w }

func (a *TryCatchAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	node, _ := execCtx[executor.CtxKeyCurrentNode].(*executor.ActionNode)
	opts, _ := execCtx[executor.CtxKeyRunOptions].(*executor.RunOptions)

	if node == nil || node.AlternativeAction == nil || a.walker == nil || opts == nil {
		return nil, nil
	}

	result, err := a.walker.WalkSubChain(ctx, execCtx, node.AlternativeAction, *opts)
	if err != nil {
		// Check if it's a flow-control signal that should propagate (Return, GoTo, Cancel).
		switch err.(type) {
		case *domain.ReturnSignal, *domain.GoToSignal, *domain.CancelledSignal:
			// These propagate through try-catch.
			return result, err
		default:
			// Catch the error — store in context and continue.
			execCtx["error_stacktrace"] = map[string]any{
				"error":      true,
				"message":    err.Error(),
				"stacktrace": err.Error(),
			}
			return nil, nil
		}
	}
	return result, nil
}

// ---- ForAction -------------------------------------------------------------
// Iterates over a list, executing the alternativeAction sub-chain for each element.
// Config: {"listObjectName": "contextKeyOfList"}
// During each iteration, sets "forItem" and "forIndex" in context.

type ForAction struct {
	walker executor.ChainWalker
}

func (a *ForAction) SetChainWalker(w executor.ChainWalker) { a.walker = w }

func (a *ForAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ListObjectName string `json:"listObjectName"`
	}
	_ = json.Unmarshal(config, &cfg)

	node, _ := execCtx[executor.CtxKeyCurrentNode].(*executor.ActionNode)
	opts, _ := execCtx[executor.CtxKeyRunOptions].(*executor.RunOptions)

	if node == nil || node.AlternativeAction == nil || a.walker == nil || opts == nil {
		return nil, nil
	}

	listVal := resolveContextValue(cfg.ListObjectName, execCtx)
	if listVal == nil {
		return nil, nil
	}

	// Coerce to []any.
	var items []any
	switch v := listVal.(type) {
	case []any:
		items = v
	case []string:
		for _, s := range v {
			items = append(items, s)
		}
	case []map[string]any:
		for _, m := range v {
			items = append(items, m)
		}
	default:
		// Try JSON round-trip to get []any.
		b, err := json.Marshal(listVal)
		if err != nil {
			return nil, nil
		}
		if err := json.Unmarshal(b, &items); err != nil {
			return nil, nil
		}
	}

	var lastResult any
	for i, item := range items {
		select {
		case <-ctx.Done():
			return nil, &domain.CancelledSignal{}
		default:
		}

		execCtx["forItem"] = item
		execCtx["forIndex"] = i

		result, err := a.walker.WalkSubChain(ctx, execCtx, node.AlternativeAction, *opts)
		if err != nil {
			switch err.(type) {
			case *domain.ContinueSignal:
				continue
			case *domain.BreakSignal:
				goto done
			case *domain.ReturnSignal, *domain.GoToSignal, *domain.CancelledSignal,
				*domain.ValidationErrorSignal:
				return result, err
			default:
				return nil, err
			}
		}
		lastResult = result
	}
done:
	// Clean up iteration variables.
	delete(execCtx, "forItem")
	delete(execCtx, "forIndex")

	return lastResult, nil
}

// ---- ForMapAction ----------------------------------------------------------
// Iterates over a map, executing the alternativeAction sub-chain for each entry.
// Config: {"mapObjectName": "contextKeyOfMap"}
// During each iteration, sets "forKey" and "forValue" in context.

type ForMapAction struct {
	walker executor.ChainWalker
}

func (a *ForMapAction) SetChainWalker(w executor.ChainWalker) { a.walker = w }

func (a *ForMapAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		MapObjectName string `json:"mapObjectName"`
	}
	_ = json.Unmarshal(config, &cfg)

	node, _ := execCtx[executor.CtxKeyCurrentNode].(*executor.ActionNode)
	opts, _ := execCtx[executor.CtxKeyRunOptions].(*executor.RunOptions)

	if node == nil || node.AlternativeAction == nil || a.walker == nil || opts == nil {
		return false, nil
	}

	mapVal := resolveContextValue(cfg.MapObjectName, execCtx)
	if mapVal == nil {
		return false, nil
	}

	// Coerce to map[string]any.
	var m map[string]any
	switch v := mapVal.(type) {
	case map[string]any:
		m = v
	case map[string]string:
		m = make(map[string]any, len(v))
		for k, val := range v {
			m[k] = val
		}
	default:
		// Try JSON round-trip.
		b, err := json.Marshal(mapVal)
		if err != nil {
			return false, nil
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return false, nil
		}
	}

	var lastResult any
	for key, value := range m {
		select {
		case <-ctx.Done():
			return nil, &domain.CancelledSignal{}
		default:
		}

		execCtx["forKey"] = key
		execCtx["forValue"] = value

		result, err := a.walker.WalkSubChain(ctx, execCtx, node.AlternativeAction, *opts)
		if err != nil {
			switch err.(type) {
			case *domain.ContinueSignal:
				continue
			case *domain.BreakSignal:
				goto done
			case *domain.ReturnSignal, *domain.GoToSignal, *domain.CancelledSignal,
				*domain.ValidationErrorSignal:
				return result, err
			default:
				return nil, err
			}
		}
		lastResult = result
	}
done:
	// Clean up iteration variables.
	delete(execCtx, "forKey")
	delete(execCtx, "forValue")

	_ = lastResult
	return true, nil
}

// ---- Helpers ---------------------------------------------------------------

// resolveContextValue resolves a potentially dot-notated path from the execution context.
// "key" → execCtx["key"]
// "key.subkey" → execCtx["key"].(map)["subkey"]
func resolveContextValue(path string, execCtx executor.ExecutionContext) any {
	if path == "" {
		return nil
	}

	if dot := strings.IndexByte(path, '.'); dot != -1 {
		key := path[:dot]
		subkey := path[dot+1:]
		val, ok := execCtx[key]
		if !ok {
			return nil
		}
		switch m := val.(type) {
		case map[string]any:
			return m[subkey]
		case map[string]string:
			return m[subkey]
		}
		return nil
	}

	return execCtx[path]
}

// setContextValue sets a value at a potentially dot-notated path in the execution context.
// "key" → execCtx["key"] = value
// "key.subkey" → execCtx["key"].(map)["subkey"] = value
func setContextValue(path string, value any, execCtx executor.ExecutionContext) {
	if path == "" {
		return
	}

	if dot := strings.IndexByte(path, '.'); dot != -1 {
		key := path[:dot]
		subkey := path[dot+1:]
		parent, ok := execCtx[key]
		if !ok {
			// Create the parent map.
			m := map[string]any{subkey: value}
			execCtx[key] = m
			return
		}
		if m, ok := parent.(map[string]any); ok {
			m[subkey] = value
			return
		}
		// Parent exists but is not a map — overwrite with a new map.
		execCtx[key] = map[string]any{subkey: value}
		return
	}

	execCtx[path] = value
}
