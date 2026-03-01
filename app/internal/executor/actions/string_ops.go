package actions

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gohnnect.internal/gohnnect/internal/executor"
)

func registerStringOps(r *executor.ActionRegistry) {
	r.Register(ActionPrefix+"StringReplaceAction", &StringReplaceAction{})
	r.Register(ActionPrefix+"CreateStringValueAction", &CreateStringValueAction{})
	r.Register(ActionPrefix+"SubstringAction", &SubstringAction{})
	r.Register(ActionPrefix+"IndexOfAction", &IndexOfAction{})
	r.Register(ActionPrefix+"RpadAction", &RpadAction{})
	r.Register(ActionPrefix+"LpadAction", &LpadAction{})
	r.Register(ActionPrefix+"RegexReplaceAction", &RegexReplaceAction{})
	r.Register(ActionPrefix+"DecimalStringFormatedStringAction", &DecimalFormatAction{})
	r.Register(ActionPrefix+"SplitStringByDelimiterAction", &SplitByDelimiterAction{})
	r.Register(ActionPrefix+"SplitStringByColumnLenghtAction", &SplitByColumnLengthAction{})
	r.Register(ActionPrefix+"SplitStringFromFileByDelimiterAction", &SplitFromFileAction{})
	r.Register(ActionPrefix+"JoinArrayIntoStringAction", &JoinArrayAction{})
	r.Register(ActionPrefix+"ConcatStringFromListStringAction", &ConcatFromListAction{})
	r.Register(ActionPrefix+"GenerateHashMD5FromString", &GenerateHashMD5Action{})
}

// ---- StringReplaceAction ---------------------------------------------------
// Uses stringInput as a template. Token substitution already happened, so the
// resolved value IS the output.
// Config: {"stringInput": "already-resolved-template"}

type StringReplaceAction struct{}

func (a *StringReplaceAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		StringInput string `json:"stringInput"`
	}
	_ = json.Unmarshal(config, &cfg)
	return cfg.StringInput, nil
}

// ---- CreateStringValueAction -----------------------------------------------
// Config: {"stringValue": "literal-or-resolved-string"}

type CreateStringValueAction struct{}

func (a *CreateStringValueAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		StringValue string `json:"stringValue"`
	}
	_ = json.Unmarshal(config, &cfg)
	return cfg.StringValue, nil
}

// ---- SubstringAction -------------------------------------------------------
// Config: {"inputString": "text", "initialIndex": 0, "endIndex": 5}

type SubstringAction struct{}

func (a *SubstringAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		InputString  string `json:"inputString"`
		InitialIndex int    `json:"initialIndex"`
		EndIndex     int    `json:"endIndex"`
	}
	_ = json.Unmarshal(config, &cfg)

	s := cfg.InputString
	begin := cfg.InitialIndex
	end := cfg.EndIndex

	if begin < 0 {
		begin = 0
	}
	if end <= 0 || end > len(s) {
		end = len(s)
	}
	if begin >= len(s) {
		return "", nil
	}
	if begin > end {
		return "", nil
	}

	return s[begin:end], nil
}

// ---- IndexOfAction ---------------------------------------------------------
// Config: {"inputString": "text", "charactersToFind": "x", "initialIndex": 0}

type IndexOfAction struct{}

func (a *IndexOfAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		InputString      string `json:"inputString"`
		CharactersToFind string `json:"charactersToFind"`
		InitialIndex     int    `json:"initialIndex"`
	}
	_ = json.Unmarshal(config, &cfg)

	s := cfg.InputString
	if cfg.InitialIndex > 0 && cfg.InitialIndex < len(s) {
		s = s[cfg.InitialIndex:]
	}

	idx := strings.Index(s, cfg.CharactersToFind)
	if idx >= 0 && cfg.InitialIndex > 0 {
		idx += cfg.InitialIndex
	}

	return strconv.Itoa(idx), nil
}

// ---- RpadAction ------------------------------------------------------------
// Config: {"inputString": "123", "charToAdd": "0", "numberOfChar": 10}

type RpadAction struct{}

func (a *RpadAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		InputString  string `json:"inputString"`
		CharToAdd    string `json:"charToAdd"`
		NumberOfChar int    `json:"numberOfChar"`
	}
	_ = json.Unmarshal(config, &cfg)

	pad := cfg.CharToAdd
	if pad == "" {
		pad = "0"
	}
	padChar := rune(pad[0])

	result := cfg.InputString
	for len(result) < cfg.NumberOfChar {
		result += string(padChar)
	}
	return result, nil
}

// ---- LpadAction ------------------------------------------------------------
// Config: {"inputString": "123", "charToAdd": "0", "numberOfChar": 10}

type LpadAction struct{}

func (a *LpadAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		InputString  string `json:"inputString"`
		CharToAdd    string `json:"charToAdd"`
		NumberOfChar int    `json:"numberOfChar"`
	}
	_ = json.Unmarshal(config, &cfg)

	pad := cfg.CharToAdd
	if pad == "" {
		pad = "0"
	}
	padChar := rune(pad[0])

	result := cfg.InputString
	for len(result) < cfg.NumberOfChar {
		result = string(padChar) + result
	}
	return result, nil
}

// ---- RegexReplaceAction ----------------------------------------------------
// Config: {"targetPath": "contextKey", "regex": "pattern", "replacement": "repl"}

type RegexReplaceAction struct{}

func (a *RegexReplaceAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		TargetPath  string `json:"targetPath"`
		Regex       string `json:"regex"`
		Replacement string `json:"replacement"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.TargetPath, execCtx)
	input := fmt.Sprintf("%v", val)

	re, err := regexp.Compile(cfg.Regex)
	if err != nil {
		return input, fmt.Errorf("RegexReplaceAction: invalid regex %q: %w", cfg.Regex, err)
	}
	return re.ReplaceAllString(input, cfg.Replacement), nil
}

// ---- DecimalStringFormatedStringAction -------------------------------------
// Config: {"decimalValue": "1234.56", "format": "#,##0.00"}
// We implement a simplified formatter that handles the common Java DecimalFormat patterns.

type DecimalFormatAction struct{}

func (a *DecimalFormatAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		DecimalValue string `json:"decimalValue"`
		Format       string `json:"format"`
	}
	_ = json.Unmarshal(config, &cfg)

	// Parse the numeric value.
	val, err := strconv.ParseFloat(strings.TrimSpace(cfg.DecimalValue), 64)
	if err != nil {
		return cfg.DecimalValue, nil // return as-is if not parseable
	}

	// Count decimal places from the format pattern.
	decimals := 0
	if dotIdx := strings.LastIndexByte(cfg.Format, '.'); dotIdx >= 0 {
		decimals = len(cfg.Format) - dotIdx - 1
	}

	formatted := strconv.FormatFloat(val, 'f', decimals, 64)

	// If format contains comma grouping, add thousands separators.
	if strings.Contains(cfg.Format, ",") {
		formatted = addThousandsSep(formatted)
	}

	return formatted, nil
}

// addThousandsSep adds comma grouping to a formatted number string.
func addThousandsSep(s string) string {
	parts := strings.SplitN(s, ".", 2)
	intPart := parts[0]

	negative := false
	if len(intPart) > 0 && intPart[0] == '-' {
		negative = true
		intPart = intPart[1:]
	}

	var b strings.Builder
	for i, c := range intPart {
		remaining := len(intPart) - i
		if i > 0 && remaining%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}

	result := b.String()
	if negative {
		result = "-" + result
	}
	if len(parts) == 2 {
		result += "." + parts[1]
	}
	return result
}

// ---- SplitStringByDelimiterAction ------------------------------------------
// Config: {"stringInput": "a;b;c", "delimiter": ";"}

type SplitByDelimiterAction struct{}

func (a *SplitByDelimiterAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		StringInput string `json:"stringInput"`
		Delimiter   string `json:"delimiter"`
	}
	_ = json.Unmarshal(config, &cfg)

	if cfg.Delimiter == "" {
		return []any{cfg.StringInput}, nil
	}

	parts := strings.Split(cfg.StringInput, cfg.Delimiter)
	// Convert to []any for consistency with Java.
	result := make([]any, len(parts))
	for i, p := range parts {
		result[i] = p
	}
	return result, nil
}

// ---- SplitStringByColumnLenghtAction ---------------------------------------
// Splits a multi-line string (from context key) by fixed column widths.
// Config: {"stringInput": "contextKey", "listColumnsSize": [10, 20, 5]}

type SplitByColumnLengthAction struct{}

func (a *SplitByColumnLengthAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		StringInput     string `json:"stringInput"`
		ListColumnsSize []int  `json:"listColumnsSize"`
	}
	_ = json.Unmarshal(config, &cfg)

	// stringInput is a context key reference.
	rawVal := resolveContextValue(cfg.StringInput, execCtx)
	input := fmt.Sprintf("%v", rawVal)

	lines := strings.Split(input, "\n")
	var result []any
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var row []any
		pos := 0
		for _, colLen := range cfg.ListColumnsSize {
			end := pos + colLen
			if end > len(line) {
				end = len(line)
			}
			if pos >= len(line) {
				row = append(row, "")
			} else {
				row = append(row, line[pos:end])
			}
			pos = end
		}
		result = append(result, row)
	}
	return result, nil
}

// ---- SplitStringFromFileByDelimiterAction ----------------------------------
// Splits a multi-line string (from context key) by delimiter, returning List<String[]>.
// Config: {"stringInput": "contextKey", "delimiter": ";"}

type SplitFromFileAction struct{}

func (a *SplitFromFileAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		StringInput string `json:"stringInput"`
		Delimiter   string `json:"delimiter"`
	}
	_ = json.Unmarshal(config, &cfg)

	rawVal := resolveContextValue(cfg.StringInput, execCtx)
	input := fmt.Sprintf("%v", rawVal)

	lines := strings.Split(input, "\n")
	var result []any
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, cfg.Delimiter)
		row := make([]any, len(parts))
		for i, p := range parts {
			row[i] = p
		}
		result = append(result, row)
	}
	return result, nil
}

// ---- JoinArrayIntoStringAction ---------------------------------------------
// Config: {"sourceArray": "contextKey", "separatorChar": ",", "prefixChar": ""}

type JoinArrayAction struct{}

func (a *JoinArrayAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceArray   string `json:"sourceArray"`
		SeparatorChar string `json:"separatorChar"`
		PrefixChar    string `json:"prefixChar"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceArray, execCtx)
	items := toStringSlice(val)

	result := strings.Join(items, cfg.SeparatorChar)
	if cfg.PrefixChar != "" {
		result = cfg.PrefixChar + result
	}
	return result, nil
}

// ---- ConcatStringFromListStringAction --------------------------------------
// Config: {"sourceList": "contextKey", "concatChar": ","}

type ConcatFromListAction struct{}

func (a *ConcatFromListAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		SourceList string `json:"sourceList"`
		ConcatChar string `json:"concatChar"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.SourceList, execCtx)
	items := toStringSlice(val)

	return strings.Join(items, cfg.ConcatChar), nil
}

// ---- GenerateHashMD5FromString ---------------------------------------------
// Config: {"stringInput": "text-to-hash"}

type GenerateHashMD5Action struct{}

func (a *GenerateHashMD5Action) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		StringInput string `json:"stringInput"`
	}
	_ = json.Unmarshal(config, &cfg)

	hash := md5.Sum([]byte(cfg.StringInput))
	return fmt.Sprintf("%x", hash), nil
}

// ---- Helpers ---------------------------------------------------------------

// toStringSlice converts various list types to []string.
func toStringSlice(val any) []string {
	if val == nil {
		return nil
	}
	switch v := val.(type) {
	case []string:
		return v
	case []any:
		result := make([]string, len(v))
		for i, item := range v {
			result[i] = fmt.Sprintf("%v", item)
		}
		return result
	default:
		return []string{fmt.Sprintf("%v", val)}
	}
}
