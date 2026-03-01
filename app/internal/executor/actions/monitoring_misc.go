package actions

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"time"

	"gohnnect.internal/gohnnect/internal/domain"
	"gohnnect.internal/gohnnect/internal/executor"
)

func registerMonitoringMisc(r *executor.ActionRegistry) {
	r.Register(ActionPrefix+"ShowErrorMessageInMonitoringAction", &ShowErrorAction{})
	r.Register(ActionPrefix+"ShowObjectDetailsInMonitoringAction", &ShowDetailsAction{})
	r.Register(ActionPrefix+"ThreadSleepAction", &ThreadSleepAction{})
	r.Register(ActionPrefix+"TestConnectionAction", &TestConnectionAction{})
	r.Register(ActionPrefix+"CreateRandomUUID", &CreateRandomUUIDAction{})
	r.Register(ActionPrefix+"ReturnLogIdentifierAction", &ReturnLogIdentifierAction{})
	r.Register(ActionPrefix+"CustomStatusReturnAction", &CustomStatusReturnAction{})
	r.Register(ActionPrefix+"ValueValidationAction", &ValueValidationAction{})
}

// ---- ShowErrorMessageInMonitoringAction ------------------------------------
// Config: {"objectName": "optionalContextKey", "message": "error message text"}
// Shows an error message in monitoring. Returns true.

type ShowErrorAction struct{}

func (a *ShowErrorAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ObjectName string `json:"objectName"`
		Message    string `json:"message"`
	}
	_ = json.Unmarshal(config, &cfg)

	msg := cfg.Message
	if cfg.ObjectName != "" {
		val := resolveContextValue(cfg.ObjectName, execCtx)
		if val != nil {
			msg = fmt.Sprintf("%v", val)
		}
	}

	// The actual monitoring line writing is handled by the chain walker's
	// logging infrastructure. We store the message for the chain walker to pick up.
	// For now, this action is a pass-through — the message is in the resolved config.
	_ = msg
	return true, nil
}

// ---- ShowObjectDetailsInMonitoringAction ------------------------------------
// Config: {"objectName": "optionalContextKey", "message": "detail message"}

type ShowDetailsAction struct{}

func (a *ShowDetailsAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ObjectName string `json:"objectName"`
		Message    string `json:"message"`
	}
	_ = json.Unmarshal(config, &cfg)

	_ = cfg
	return true, nil
}

// ---- ThreadSleepAction -----------------------------------------------------
// Config: {"sleepTimeInMillis": 5000}

type ThreadSleepAction struct{}

func (a *ThreadSleepAction) Execute(ctx context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		SleepTimeInMillis json.Number `json:"sleepTimeInMillis"`
	}
	_ = json.Unmarshal(config, &cfg)

	ms, err := cfg.SleepTimeInMillis.Int64()
	if err != nil {
		// Try parsing as string.
		if s := cfg.SleepTimeInMillis.String(); s != "" {
			ms, _ = strconv.ParseInt(s, 10, 64)
		}
	}

	if ms <= 0 {
		return "0", nil
	}

	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return nil, &domain.CancelledSignal{}
	case <-timer.C:
		return strconv.FormatInt(ms, 10), nil
	}
}

// ---- TestConnectionAction --------------------------------------------------
// Config: {"host": "hostname", "port": 443, "payload": "optional"}

type TestConnectionAction struct{}

func (a *TestConnectionAction) Execute(ctx context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		Host    string `json:"host"`
		Port    int    `json:"port"`
		Payload string `json:"payload"`
	}
	_ = json.Unmarshal(config, &cfg)

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)

	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Sprintf("FAILED: %v", err), nil
	}
	defer conn.Close()

	if cfg.Payload != "" {
		_, _ = conn.Write([]byte(cfg.Payload))
	}

	return "OK", nil
}

// ---- CreateRandomUUID ------------------------------------------------------

type CreateRandomUUIDAction struct{}

func (a *CreateRandomUUIDAction) Execute(_ context.Context, _ json.RawMessage, _ executor.ExecutionContext) (any, error) {
	return newUUID(), nil
}

// newUUID generates a v4 UUID without external dependencies.
func newUUID() string {
	var buf [16]byte
	_, _ = rand.Read(buf[:])
	buf[6] = (buf[6] & 0x0f) | 0x40 // version 4
	buf[8] = (buf[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16])
}

// ---- ReturnLogIdentifierAction ---------------------------------------------
// Returns the monitoring process ID from context.

type ReturnLogIdentifierAction struct{}

func (a *ReturnLogIdentifierAction) Execute(_ context.Context, _ json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	// The process ID is stored by the execution handler in the context.
	if id, ok := execCtx["monitoringProcessId"]; ok {
		return fmt.Sprintf("%v", id), nil
	}
	return "", nil
}

// ---- CustomStatusReturnAction ----------------------------------------------
// Config: {"message": "response message", "statusCode": 201, "baseMapName": "optionalContextKey"}

type CustomStatusReturnAction struct{}

func (a *CustomStatusReturnAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		Message     string `json:"message"`
		StatusCode  int    `json:"statusCode"`
		BaseMapName string `json:"baseMapName"`
	}
	_ = json.Unmarshal(config, &cfg)

	result := map[string]any{
		"status":         cfg.StatusCode,
		"responseStatus": true,
		"message":        cfg.Message,
	}

	// If baseMapName is set, merge with an existing map from context.
	if cfg.BaseMapName != "" {
		base := resolveContextValue(cfg.BaseMapName, execCtx)
		if m, ok := base.(map[string]any); ok {
			for k, v := range m {
				result[k] = v
			}
			result["status"] = cfg.StatusCode
			result["responseStatus"] = true
		}
	}

	return result, nil
}

// ---- ValueValidationAction -------------------------------------------------
// Config: {"targetPath": "contextKey", "validation": "NOT_NULL|NOT_EMPTY|...",
//          "parameters": [...], "valueIsOptional": false,
//          "fieldName": "field", "message": "error msg",
//          "stopExecution": true, "apiFormat": false}

type ValueValidationAction struct{}

func (a *ValueValidationAction) Execute(_ context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		TargetPath      string   `json:"targetPath"`
		Validation      string   `json:"validation"`
		Parameters      []string `json:"parameters"`
		ValueIsOptional bool     `json:"valueIsOptional"`
		FieldName       string   `json:"fieldName"`
		Message         string   `json:"message"`
		StopExecution   bool     `json:"stopExecution"`
		APIFormat       bool     `json:"apiFormat"`
	}
	_ = json.Unmarshal(config, &cfg)

	val := resolveContextValue(cfg.TargetPath, execCtx)

	valid := true
	switch cfg.Validation {
	case "NOT_NULL":
		valid = val != nil
	case "NOT_EMPTY":
		if val == nil {
			valid = false
		} else {
			str := fmt.Sprintf("%v", val)
			valid = str != ""
		}
	case "MIN_LENGTH":
		if val != nil && len(cfg.Parameters) > 0 {
			minLen, _ := strconv.Atoi(cfg.Parameters[0])
			valid = len(fmt.Sprintf("%v", val)) >= minLen
		}
	case "MAX_LENGTH":
		if val != nil && len(cfg.Parameters) > 0 {
			maxLen, _ := strconv.Atoi(cfg.Parameters[0])
			valid = len(fmt.Sprintf("%v", val)) <= maxLen
		}
	case "NUMERIC":
		if val != nil {
			_, err := strconv.ParseFloat(fmt.Sprintf("%v", val), 64)
			valid = err == nil
		}
	case "EMAIL":
		if val != nil {
			str := fmt.Sprintf("%v", val)
			valid = len(str) > 3 && contains(str, "@") && contains(str, ".")
		}
	}

	if cfg.ValueIsOptional && val == nil {
		valid = true
	}

	if !valid {
		msg := cfg.Message
		if msg == "" {
			msg = fmt.Sprintf("Validation failed for field %q: %s", cfg.FieldName, cfg.Validation)
		}
		if cfg.StopExecution {
			return nil, &domain.ValidationErrorSignal{
				Status:    400,
				Message:   msg,
				APIFormat: cfg.APIFormat,
			}
		}
		return msg, nil
	}

	return "OK", nil
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsStr(s, substr))
}

func containsStr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
