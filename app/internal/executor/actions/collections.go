package actions

import (
	"context"
	"encoding/json"
	"fmt"

	"gohnnect.internal/gohnnect/internal/executor"
)

func registerCollections(r *executor.ActionRegistry) {
	r.Register(ActionPrefix+"ListStringAction", &ListStringAction{})
	r.Register(ActionPrefix+"CreateEmptyListAction", &CreateEmptyListAction{})
	r.Register(ActionPrefix+"CreateEmptyMapAction", &CreateEmptyMapAction{})
	r.Register(ActionPrefix+"AddObjectToListAction", &AddObjectToListAction{})
	r.Register(ActionPrefix+"AddStringToListStringAction", &AddStringToListAction{})
	r.Register(ActionPrefix+"RemoveObjectFromListAction", &RemoveObjectFromListAction{})
	r.Register(ActionPrefix+"AddObjectToMapAction", &AddObjectToMapAction{})
	r.Register(ActionPrefix+"RemoveStringFromMapAction", &RemoveStringFromMapAction{})
	r.Register(ActionPrefix+"ExtractMapKeysToListStringAction", &ExtractMapKeysAction{})
	r.Register(ActionPrefix+"ReturnObjectByIndexFromListAction", &ReturnByIndexFromListAction{})
	r.Register(ActionPrefix+"ReturnObjectByIndexFromArrayAction", &ReturnByIndexFromArrayAction{})
}

// ---- ListStringAction ------------------------------------------------------
// Config: {"listaString": ["a", "b", "c"]}

type ListStringAction struct{}

func (a *ListStringAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		ListaString []string `json:"listaString"`
	}
	_ = json.Unmarshal(config, &cfg)

	// Return as []any for Java compatibility.
	result := make([]any, len(cfg.ListaString))
	for i, s := range cfg.ListaString {
		result[i] = s
	}
	return result, nil
}

// ---- CreateEmptyListAction -------------------------------------------------

type CreateEmptyListAction struct{}

func (a *CreateEmptyListAction) Execute(_ context.Context, _ json.RawMessage, _ executor.ExecutionContext) (any, error) {
	return []any{}, nil
}

// ---- CreateEmptyMapAction --------------------------------------------------

type CreateEmptyMapAction struct{}

func (a *CreateEmptyMapAction) Execute(_ context.Context, _ json.RawMessage, _ executor.ExecutionContext) (any, error) {
	return map[string]any{}, nil
}

// ---- AddObjectToListAction -------------------------------------------------
// Config: {"sourceList": "contextKeyOfList", "sourceObjectToAdd": "contextKeyOfObject"}

type AddObjectToListAction struct{}

func (a *AddObjectToListAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceList        string `json:"sourceList"`
		SourceObjectToAdd string `json:"sourceObjectToAdd"`
	}
	_ = json.Unmarshal(config, &cfg)

	listVal := resolveContextValue(cfg.SourceList, execCtx)
	objVal := resolveContextValue(cfg.SourceObjectToAdd, execCtx)

	list, ok := listVal.([]any)
	if !ok {
		return false, nil
	}

	list = append(list, objVal)
	// Update the context with the new list (since append may reallocate).
	setContextValue(cfg.SourceList, list, execCtx)

	return true, nil
}

// ---- AddStringToListStringAction -------------------------------------------
// Config: {"sourceString": "contextKeyOfString", "sourceListStr": "contextKeyOfList"}

type AddStringToListAction struct{}

func (a *AddStringToListAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceString  string `json:"sourceString"`
		SourceListStr string `json:"sourceListStr"`
	}
	_ = json.Unmarshal(config, &cfg)

	strVal := resolveContextValue(cfg.SourceString, execCtx)
	listVal := resolveContextValue(cfg.SourceListStr, execCtx)

	str := fmt.Sprintf("%v", strVal)

	switch v := listVal.(type) {
	case []any:
		v = append(v, str)
		setContextValue(cfg.SourceListStr, v, execCtx)
		return v, nil
	case []string:
		v = append(v, str)
		// Convert to []any for consistency.
		result := make([]any, len(v))
		for i, s := range v {
			result[i] = s
		}
		setContextValue(cfg.SourceListStr, result, execCtx)
		return result, nil
	default:
		// Create a new list.
		result := []any{str}
		setContextValue(cfg.SourceListStr, result, execCtx)
		return result, nil
	}
}

// ---- RemoveObjectFromListAction --------------------------------------------
// Config: {"sourceList": "contextKeyOfList", "sourceObjectToRemove": "contextKeyOfObject"}

type RemoveObjectFromListAction struct{}

func (a *RemoveObjectFromListAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceList           string `json:"sourceList"`
		SourceObjectToRemove string `json:"sourceObjectToRemove"`
	}
	_ = json.Unmarshal(config, &cfg)

	listVal := resolveContextValue(cfg.SourceList, execCtx)
	objVal := resolveContextValue(cfg.SourceObjectToRemove, execCtx)

	list, ok := listVal.([]any)
	if !ok {
		return false, nil
	}

	objStr := fmt.Sprintf("%v", objVal)
	for i, item := range list {
		if fmt.Sprintf("%v", item) == objStr {
			list = append(list[:i], list[i+1:]...)
			setContextValue(cfg.SourceList, list, execCtx)
			return true, nil
		}
	}

	return false, nil
}

// ---- AddObjectToMapAction --------------------------------------------------
// Config: {"sourceMap": "contextKeyOfMap", "keyMap": "theMapKey", "sourceObjectToAdd": "contextKeyOfValue"}

type AddObjectToMapAction struct{}

func (a *AddObjectToMapAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceMap         string `json:"sourceMap"`
		KeyMap            string `json:"keyMap"`
		SourceObjectToAdd string `json:"sourceObjectToAdd"`
	}
	_ = json.Unmarshal(config, &cfg)

	mapVal := resolveContextValue(cfg.SourceMap, execCtx)
	objVal := resolveContextValue(cfg.SourceObjectToAdd, execCtx)

	m, ok := mapVal.(map[string]any)
	if !ok {
		return false, nil
	}

	m[cfg.KeyMap] = objVal
	return true, nil
}

// ---- RemoveStringFromMapAction ---------------------------------------------
// Config: {"sourceList": "contextKeyOfMap", "mapStringKey": "keyToRemove"}

type RemoveStringFromMapAction struct{}

func (a *RemoveStringFromMapAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceList   string `json:"sourceList"`
		MapStringKey string `json:"mapStringKey"`
	}
	_ = json.Unmarshal(config, &cfg)

	mapVal := resolveContextValue(cfg.SourceList, execCtx)

	m, ok := mapVal.(map[string]any)
	if !ok {
		return false, nil
	}

	_, existed := m[cfg.MapStringKey]
	delete(m, cfg.MapStringKey)
	return existed, nil
}

// ---- ExtractMapKeysToListStringAction --------------------------------------
// Config: {"sourceObject": "contextKeyOfMap"}

type ExtractMapKeysAction struct{}

func (a *ExtractMapKeysAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObject string `json:"sourceObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	mapVal := resolveContextValue(cfg.SourceObject, execCtx)
	m, ok := mapVal.(map[string]any)
	if !ok {
		return []any{}, nil
	}

	keys := make([]any, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys, nil
}

// ---- ReturnObjectByIndexFromListAction -------------------------------------
// Config: {"sourceObjectArray": "contextKeyOfList", "indexOfObject": 0}

type ReturnByIndexFromListAction struct{}

func (a *ReturnByIndexFromListAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceObjectArray string `json:"sourceObjectArray"`
		IndexOfObject     *int   `json:"indexOfObject"`
	}
	_ = json.Unmarshal(config, &cfg)

	idx := 0
	if cfg.IndexOfObject != nil {
		idx = *cfg.IndexOfObject
	}

	val := resolveContextValue(cfg.SourceObjectArray, execCtx)
	list, ok := val.([]any)
	if !ok || idx < 0 || idx >= len(list) {
		return nil, nil
	}
	return list[idx], nil
}

// ---- ReturnObjectByIndexFromArrayAction ------------------------------------
// Same as above but for arrays (same behavior in Go).

type ReturnByIndexFromArrayAction struct{}

func (a *ReturnByIndexFromArrayAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	return (&ReturnByIndexFromListAction{}).Execute(ctx, config, execCtx)
}
