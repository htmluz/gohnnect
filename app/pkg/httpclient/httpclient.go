// Package httpclient provides an internal HTTP client that injects platform
// inter-service headers on every outbound call.
package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Client is an HTTP client that injects senior-api-key and other platform headers.
type Client struct {
	base       string
	apiKey     string
	httpClient *http.Client
}

// New creates a new Client with the given base URL and API key.
func New(baseURL, seniorAPIKey string) *Client {
	return &Client{
		base:   baseURL,
		apiKey: seniorAPIKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Post sends a POST request to path with the JSON-encoded body.
func (c *Client) Post(ctx context.Context, path string, body any) (*http.Response, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("httpclient: marshal body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("httpclient: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	c.injectHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("httpclient: post %s: %w", path, err)
	}
	return resp, nil
}

// Get sends a GET request to path.
func (c *Client) Get(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, fmt.Errorf("httpclient: create request: %w", err)
	}
	c.injectHeaders(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("httpclient: get %s: %w", path, err)
	}
	return resp, nil
}

func (c *Client) injectHeaders(req *http.Request) {
	if c.apiKey != "" {
		req.Header.Set("senior-api-key", c.apiKey)
	}
}
