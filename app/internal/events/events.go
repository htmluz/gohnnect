// Package events provides fire-and-forget API_OPERATION event emission.
// Every CRUD mutation on workflows, credentials, and parameters emits an event
// as an async POST to POST {SC_URL}/common/events.
package events

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// Emitter sends API_OPERATION events to the configured SC_URL.
type Emitter struct {
	scURL      string
	httpClient *http.Client
	logger     *slog.Logger
}

// New creates an Emitter.
func New(scURL string, logger *slog.Logger) *Emitter {
	return &Emitter{
		scURL: scURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger: logger,
	}
}

// EventPayload is the wire format for API_OPERATION events.
type EventPayload struct {
	EventType    string `json:"eventType"`
	ClientPrefix string `json:"clientPrefix"`
	JSON         string `json:"json"`
}

// innerJSON is the content of the JSON field in EventPayload.
type innerJSON struct {
	Module    string `json:"module"`
	ID        string `json:"id"`
	Username  string `json:"username"`
	Operation string `json:"operation"`
}

// Emit sends a fire-and-forget API_OPERATION event.
// It is a no-op if lastModifiedBy is empty or "null".
func (e *Emitter) Emit(clientPrefix, module, resourceID, lastModifiedBy, operation string) {
	if lastModifiedBy == "" || lastModifiedBy == "null" {
		return
	}

	inner, err := json.Marshal(innerJSON{
		Module:    module,
		ID:        resourceID,
		Username:  lastModifiedBy,
		Operation: operation,
	})
	if err != nil {
		e.logger.Error("events: marshal inner json", "error", err)
		return
	}

	payload := EventPayload{
		EventType:    "API_OPERATION",
		ClientPrefix: clientPrefix,
		JSON:         string(inner),
	}

	go func() {
		if err := e.send(payload); err != nil {
			e.logger.Warn("events: emit failed (fire-and-forget)", "error", err, "module", module, "id", resourceID)
		}
	}()
}

func (e *Emitter) send(payload EventPayload) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("events: marshal payload: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.scURL+"/common/events", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("events: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("events: post: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("events: server returned %d", resp.StatusCode)
	}
	return nil
}
