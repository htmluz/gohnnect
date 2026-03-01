package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gohnnect.internal/gohnnect/internal/executor"
)

func registerDateTime(r *executor.ActionRegistry) {
	r.Register(ActionPrefix+"DateNowAction", &DateNowAction{})
	r.Register(ActionPrefix+"LocalDateNowAction", &LocalDateNowAction{})
	r.Register(ActionPrefix+"DateNowTimestampAction", &DateNowTimestampAction{})
	r.Register(ActionPrefix+"ConvertDateToStringAction", &ConvertDateToStringAction{})
	r.Register(ActionPrefix+"ConvertLocalDateToStringAction", &ConvertLocalDateToStringAction{})
	r.Register(ActionPrefix+"ConvertStringToLocalDate", &ConvertStringToLocalDateAction{})
	r.Register(ActionPrefix+"ConvertDateToLocalDateAction", &ConvertDateToLocalDateAction{})
	r.Register(ActionPrefix+"ConvertLocalDateToDateAction", &ConvertLocalDateToDateAction{})
	r.Register(ActionPrefix+"ConvertDateStringToNewFormatDateString", &ConvertDateStringReformatAction{})
	r.Register(ActionPrefix+"SumDayInDateAction", &SumDaysAction{})
	r.Register(ActionPrefix+"DaysBetweenDatesActions", &DaysBetweenAction{})
	r.Register(ActionPrefix+"DateOperationsAction", &DateOperationsAction{})
}

// ---- DateNowAction ---------------------------------------------------------
// Returns current UTC time as ISO 8601 string.

type DateNowAction struct{}

func (a *DateNowAction) Execute(_ context.Context, _ json.RawMessage, _ executor.ExecutionContext) (any, error) {
	return time.Now().UTC().Format(time.RFC3339), nil
}

// ---- LocalDateNowAction ----------------------------------------------------
// Returns current local date as yyyy-MM-dd.

type LocalDateNowAction struct{}

func (a *LocalDateNowAction) Execute(_ context.Context, _ json.RawMessage, _ executor.ExecutionContext) (any, error) {
	return time.Now().Format("2006-01-02"), nil
}

// ---- DateNowTimestampAction ------------------------------------------------
// Config: {"dateTimeZone": "America/Sao_Paulo", "pattern": "dd/MM/yyyy", "days": 0}

type DateNowTimestampAction struct{}

func (a *DateNowTimestampAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		DateTimeZone string `json:"dateTimeZone"`
		Pattern      string `json:"pattern"`
		Days         int    `json:"days"`
	}
	_ = json.Unmarshal(config, &cfg)

	if cfg.Pattern == "" {
		cfg.Pattern = "dd/MM/yyyy"
	}

	now := time.Now()
	if cfg.DateTimeZone != "" {
		if loc, err := time.LoadLocation(cfg.DateTimeZone); err == nil {
			now = now.In(loc)
		}
	}

	if cfg.Days != 0 {
		now = now.AddDate(0, 0, cfg.Days)
	}

	return now.Format(javaPatternToGo(cfg.Pattern)), nil
}

// ---- ConvertDateToStringAction ---------------------------------------------
// Config: {"dateToConvert": "contextKey", "pattern": "dd/MM/yyyy"}

type ConvertDateToStringAction struct{}

func (a *ConvertDateToStringAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		DateToConvert string `json:"dateToConvert"`
		Pattern       string `json:"pattern"`
	}
	_ = json.Unmarshal(config, &cfg)

	if cfg.Pattern == "" {
		cfg.Pattern = "dd/MM/yyyy"
	}

	val := resolveContextValue(cfg.DateToConvert, execCtx)
	t := parseAnyDate(val)
	if t.IsZero() {
		return "", nil
	}

	return t.Format(javaPatternToGo(cfg.Pattern)), nil
}

// ---- ConvertLocalDateToStringAction ----------------------------------------

type ConvertLocalDateToStringAction struct{}

func (a *ConvertLocalDateToStringAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	// Same implementation as ConvertDateToStringAction.
	return (&ConvertDateToStringAction{}).Execute(ctx, config, execCtx)
}

// ---- ConvertStringToLocalDate ----------------------------------------------
// Config: {"dateToConvert": "contextKey", "pattern": "dd/MM/yyyy"}

type ConvertStringToLocalDateAction struct{}

func (a *ConvertStringToLocalDateAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		DateToConvert string `json:"dateToConvert"`
		Pattern       string `json:"pattern"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.DateToConvert, execCtx)
	str := fmt.Sprintf("%v", val)

	goPattern := javaPatternToGo(cfg.Pattern)
	t, err := time.Parse(goPattern, str)
	if err != nil {
		return str, nil
	}
	return t.Format("2006-01-02"), nil
}

// ---- ConvertDateToLocalDateAction ------------------------------------------
// Config: {"targetPath": "contextKeyOfDate"}

type ConvertDateToLocalDateAction struct{}

func (a *ConvertDateToLocalDateAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		TargetPath string `json:"targetPath"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.TargetPath, execCtx)
	t := parseAnyDate(val)
	if t.IsZero() {
		return "", nil
	}
	return t.Format("2006-01-02"), nil
}

// ---- ConvertLocalDateToDateAction ------------------------------------------

type ConvertLocalDateToDateAction struct{}

func (a *ConvertLocalDateToDateAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		TargetPath string `json:"targetPath"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.TargetPath, execCtx)
	t := parseAnyDate(val)
	if t.IsZero() {
		return "", nil
	}
	return t.Format(time.RFC3339), nil
}

// ---- ConvertDateStringToNewFormatDateString ---------------------------------
// Config: {"dateToConvert": "contextKey", "patternFrom": "dd/MM/yyyy", "patternTo": "yyyy-MM-dd"}

type ConvertDateStringReformatAction struct{}

func (a *ConvertDateStringReformatAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		DateToConvert string `json:"dateToConvert"`
		PatternFrom   string `json:"patternFrom"`
		PatternTo     string `json:"patternTo"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.DateToConvert, execCtx)
	str := fmt.Sprintf("%v", val)

	goFrom := javaPatternToGo(cfg.PatternFrom)
	goTo := javaPatternToGo(cfg.PatternTo)

	t, err := time.Parse(goFrom, str)
	if err != nil {
		return str, nil
	}
	return t.Format(goTo), nil
}

// ---- SumDayInDateAction ----------------------------------------------------
// Config: {"dateToConvert": "contextKey", "days": 5, "datePattern": "dd/MM/yyyy"}

type SumDaysAction struct{}

func (a *SumDaysAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		DateToConvert string `json:"dateToConvert"`
		Days          int    `json:"days"`
		DatePattern   string `json:"datePattern"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.DateToConvert, execCtx)
	t := parseAnyDate(val)
	if t.IsZero() {
		return "", nil
	}

	t = t.AddDate(0, 0, cfg.Days)

	if cfg.DatePattern != "" {
		return t.Format(javaPatternToGo(cfg.DatePattern)), nil
	}
	return t.Format("2006-01-02"), nil
}

// ---- DaysBetweenDatesActions -----------------------------------------------
// Config: {"startDate": "contextKeyStart", "endDate": "contextKeyEnd"}

type DaysBetweenAction struct{}

func (a *DaysBetweenAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		StartDate string `json:"startDate"`
		EndDate   string `json:"endDate"`
	}
	_ = json.Unmarshal(config, &cfg)

	startVal := resolveContextValue(cfg.StartDate, execCtx)
	endVal := resolveContextValue(cfg.EndDate, execCtx)

	start := parseAnyDate(startVal)
	end := parseAnyDate(endVal)

	if start.IsZero() || end.IsZero() {
		return int64(0), nil
	}

	days := int64(math.Round(end.Sub(start).Hours() / 24))
	return days, nil
}

// ---- DateOperationsAction --------------------------------------------------
// Config: {"targetPath": "contextKeyOfDate", "operations": [{"field":"DAY","amount":5},{"field":"MONTH","amount":-1}]}

type DateOperationsAction struct{}

type dateOp struct {
	Field  string `json:"field"`
	Amount int    `json:"amount"`
}

func (a *DateOperationsAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		TargetPath string   `json:"targetPath"`
		Operations []dateOp `json:"operations"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.TargetPath, execCtx)
	t := parseAnyDate(val)
	if t.IsZero() {
		return "", nil
	}

	for _, op := range cfg.Operations {
		switch strings.ToUpper(op.Field) {
		case "DAY":
			t = t.AddDate(0, 0, op.Amount)
		case "MONTH":
			t = t.AddDate(0, op.Amount, 0)
		case "YEAR":
			t = t.AddDate(op.Amount, 0, 0)
		case "HOUR":
			t = t.Add(time.Duration(op.Amount) * time.Hour)
		case "MINUTE":
			t = t.Add(time.Duration(op.Amount) * time.Minute)
		case "SECOND":
			t = t.Add(time.Duration(op.Amount) * time.Second)
		}
	}

	return t.Format(time.RFC3339), nil
}

// ---- Helpers ---------------------------------------------------------------

// javaPatternToGo converts a Java SimpleDateFormat pattern to a Go time layout.
// Handles the most common patterns used in workflows.
func javaPatternToGo(pattern string) string {
	if pattern == "" {
		return "2006-01-02"
	}

	r := strings.NewReplacer(
		"yyyy", "2006",
		"yy", "06",
		"MMMM", "January",
		"MMM", "Jan",
		"MM", "01",
		"dd", "02",
		"HH", "15",
		"hh", "03",
		"mm", "04",
		"ss", "05",
		"SSS", "000",
		"SS", "00",
		"S", "0",
		"a", "PM",
		"EEEE", "Monday",
		"EEE", "Mon",
		"ZZZZ", "-07:00",
		"ZZZ", "-0700",
		"ZZ", "-0700",
		"Z", "-0700",
		"XXX", "-07:00",
		"XX", "-0700",
		"X", "-07",
	)
	return r.Replace(pattern)
}

// parseAnyDate attempts to parse various date representations into time.Time.
func parseAnyDate(val any) time.Time {
	if val == nil {
		return time.Time{}
	}

	switch v := val.(type) {
	case time.Time:
		return v
	case *time.Time:
		if v != nil {
			return *v
		}
		return time.Time{}
	case string:
		return parseTimeString(v)
	case float64:
		// Epoch millis.
		return time.UnixMilli(int64(v))
	case int64:
		return time.UnixMilli(v)
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return time.UnixMilli(n)
		}
	}
	// Try stringifying.
	return parseTimeString(fmt.Sprintf("%v", val))
}

// parseTimeString tries common date formats.
func parseTimeString(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" || s == "<nil>" {
		return time.Time{}
	}

	// Try epoch millis if it's a number.
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && len(s) > 8 {
		return time.UnixMilli(n)
	}

	formats := []string{
		time.RFC3339,
		time.RFC3339Nano,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
		"02/01/2006",
		"02/01/2006 15:04:05",
		"01/02/2006",
		"01/02/2006 15:04:05",
		"02-01-2006",
		"01-02-2006",
		"2006/01/02",
		"20060102",
		time.DateTime,
		time.DateOnly,
	}

	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
