package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/executor"
	"gohnnect.internal/gohnnect/internal/repository"
)

// ---------------------------------------------------------------------------
// FromToAction — forward lookup: (collection, from) → to
// ---------------------------------------------------------------------------

type fromToAction struct {
	deps *Deps
}

func (a *fromToAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		Collection string `json:"collection"`
		From       string `json:"from"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("FromToAction: bad config: %w", err)
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	ft, err := a.deps.FromToRepo.GetByFromAndCollection(ctx, schema, cp, cfg.Collection, cfg.From)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", nil // Java returns null/empty on miss
		}
		return nil, fmt.Errorf("FromToAction: %w", err)
	}
	return ft.To, nil
}

// ---------------------------------------------------------------------------
// FromToByValueAction — reverse lookup: (collection, to) → from
// Config field "from" confusingly holds the to_value to search for.
// ---------------------------------------------------------------------------

type fromToByValueAction struct {
	deps *Deps
}

func (a *fromToByValueAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		Collection string `json:"collection"`
		From       string `json:"from"` // actually the to_value to search for
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("FromToByValueAction: bad config: %w", err)
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	ft, err := a.deps.FromToRepo.GetByToAndCollection(ctx, schema, cp, cfg.Collection, cfg.From)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", nil
		}
		return nil, fmt.Errorf("FromToByValueAction: %w", err)
	}
	return ft.From, nil
}

// ---------------------------------------------------------------------------
// ListFromToByValueAction — reverse multi-lookup: (collection, to) → JSON array of from values
// ---------------------------------------------------------------------------

type listFromToByValueAction struct {
	deps *Deps
}

func (a *listFromToByValueAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		Collection string `json:"collection"`
		To         string `json:"to"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("ListFromToByValueAction: bad config: %w", err)
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	froms, err := a.deps.FromToRepo.ListFromByToAndCollection(ctx, schema, cp, cfg.Collection, cfg.To)
	if err != nil {
		return nil, fmt.Errorf("ListFromToByValueAction: %w", err)
	}

	// Java returns a JSON array string.
	if froms == nil {
		froms = []string{}
	}
	b, _ := json.Marshal(froms)
	return string(b), nil
}

// ---------------------------------------------------------------------------
// GetFromToCollectionAction — get entire collection with returnFormat (MAP/JSON/XML)
// ---------------------------------------------------------------------------

type getFromToCollectionAction struct {
	deps *Deps
}

func (a *getFromToCollectionAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		Collection   string `json:"collection"`
		ReturnFormat string `json:"returnFormat"` // MAP, JSON, or XML
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("GetFromToCollectionAction: bad config: %w", err)
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	entries, err := a.deps.FromToRepo.ListByCollection(ctx, schema, cp, cfg.Collection)
	if err != nil {
		return nil, fmt.Errorf("GetFromToCollectionAction: %w", err)
	}

	format := strings.ToUpper(cfg.ReturnFormat)
	switch format {
	case "JSON":
		items := fromToSliceToMaps(entries)
		b, _ := json.Marshal(items)
		return string(b), nil

	case "XML":
		var sb strings.Builder
		sb.WriteString("<fromtos>")
		for _, ft := range entries {
			sb.WriteString("<fromto>")
			sb.WriteString("<from>")
			sb.WriteString(xmlEscape(ft.From))
			sb.WriteString("</from>")
			sb.WriteString("<to>")
			sb.WriteString(xmlEscape(ft.To))
			sb.WriteString("</to>")
			sb.WriteString("</fromto>")
		}
		sb.WriteString("</fromtos>")
		return sb.String(), nil

	default: // MAP or unrecognised
		return fromToSliceToMaps(entries), nil
	}
}

// ---------------------------------------------------------------------------
// FromToCollectionsAction — deprecated alias for GetFromToCollectionAction (MAP-only)
// ---------------------------------------------------------------------------

type fromToCollectionsAction struct {
	deps *Deps
}

func (a *fromToCollectionsAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		Collection string `json:"collection"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("FromToCollectionsAction: bad config: %w", err)
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	entries, err := a.deps.FromToRepo.ListByCollection(ctx, schema, cp, cfg.Collection)
	if err != nil {
		return nil, fmt.Errorf("FromToCollectionsAction: %w", err)
	}
	return fromToSliceToMaps(entries), nil
}

// ---------------------------------------------------------------------------
// CreateOrReplaceStringToFromToAction — upsert a fromto mapping
// ---------------------------------------------------------------------------

type createOrReplaceStringToFromToAction struct {
	deps *Deps
}

func (a *createOrReplaceStringToFromToAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		Collection string `json:"collection"`
		From       string `json:"from"`
		To         string `json:"to"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("CreateOrReplaceStringToFromToAction: bad config: %w", err)
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	ft := &domain.FromTo{
		Collection:     cfg.Collection,
		From:           cfg.From,
		To:             cfg.To,
		ClientPrefix:   cp,
		LastModifiedBy: "workflow",
	}

	// Try update first; if not found, create.
	err := a.deps.FromToRepo.Update(ctx, schema, ft)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			if createErr := a.deps.FromToRepo.Create(ctx, schema, ft); createErr != nil {
				return nil, fmt.Errorf("CreateOrReplaceStringToFromToAction: create: %w", createErr)
			}
			return cfg.To, nil
		}
		return nil, fmt.Errorf("CreateOrReplaceStringToFromToAction: update: %w", err)
	}
	return cfg.To, nil
}

// ---------------------------------------------------------------------------
// RemoveStringFromToAction — delete a fromto mapping
// ---------------------------------------------------------------------------

type removeStringFromToAction struct {
	deps *Deps
}

func (a *removeStringFromToAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		Collection string `json:"collection"`
		From       string `json:"from"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("RemoveStringFromToAction: bad config: %w", err)
	}

	schema := schemaFor(a.deps, execCtx)
	cp := clientPrefix(execCtx)

	err := a.deps.FromToRepo.Delete(ctx, schema, cp, cfg.Collection, cfg.From)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, fmt.Errorf("RemoveStringFromToAction: %w", err)
	}
	return "ok", nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// fromToSliceToMaps converts a []domain.FromTo to a []map[string]any for serialisation.
func fromToSliceToMaps(entries []domain.FromTo) []map[string]any {
	result := make([]map[string]any, len(entries))
	for i, ft := range entries {
		result[i] = map[string]any{
			"from": ft.From,
			"to":   ft.To,
		}
	}
	return result
}

// xmlEscape escapes the 5 XML special characters.
func xmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	s = strings.ReplaceAll(s, "'", "&apos;")
	return s
}

// registerFromTo registers all fromto-related actions.
func registerFromTo(r *executor.ActionRegistry, deps *Deps) {
	r.Register(ActionPrefix+"FromToAction", &fromToAction{deps: deps})
	r.Register(ActionPrefix+"FromToByValueAction", &fromToByValueAction{deps: deps})
	r.Register(ActionPrefix+"ListFromToByValueAction", &listFromToByValueAction{deps: deps})
	r.Register(ActionPrefix+"GetFromToCollectionAction", &getFromToCollectionAction{deps: deps})
	r.Register(ActionPrefix+"FromToCollectionsAction", &fromToCollectionsAction{deps: deps})
	r.Register(ActionPrefix+"CreateOrReplaceStringToFromToAction", &createOrReplaceStringToFromToAction{deps: deps})
	r.Register(ActionPrefix+"RemoveStringFromToAction", &removeStringFromToAction{deps: deps})
}
