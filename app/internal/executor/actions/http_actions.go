package actions

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gohnnect.internal/gohnnect/internal/crypto"
	"gohnnect.internal/gohnnect/internal/executor"
)

// ---------------------------------------------------------------------------
// Shared HTTP helpers
// ---------------------------------------------------------------------------

// httpActionConfig is the shared config layout for REST/SOAP/OAuth actions.
type httpActionConfig struct {
	URL                   string `json:"wsUrl"`
	Method                string `json:"wsMethod"`
	AuthType              string `json:"wsAuthenticationType"`
	AuthToken             string `json:"wsAuthenticationToken"`
	CredentialName        string `json:"credentialName"`
	CustomHeader          string `json:"customHeader"`
	IgnoreException       bool   `json:"ignoreException"`
	Content               string `json:"content"`
	ReturnEncoding        string `json:"returnEncoding"`
	ResponseType          string `json:"responseType"`
	ConnectAndReadTimeout int    `json:"connectAndReadTimeout"` // ms, default 720000
	SSLValidation         string `json:"sslValidation"`         // "S" = skip TLS verification
}

const defaultHTTPTimeout = 720000 // 12 minutes in ms

// buildHTTPClient creates an *http.Client with the configured timeout and TLS settings.
func buildHTTPClient(cfg *httpActionConfig) *http.Client {
	timeout := cfg.ConnectAndReadTimeout
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.SSLValidation == "S" {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // required for backward compat
	}

	return &http.Client{
		Timeout:   time.Duration(timeout) * time.Millisecond,
		Transport: transport,
	}
}

// applyAuth sets auth headers on the request based on config and optional credential.
func applyAuth(req *http.Request, cfg *httpActionConfig, username, password string) {
	switch strings.ToLower(cfg.AuthType) {
	case "basic":
		if username != "" {
			req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString(
				[]byte(username+":"+password)))
		} else if cfg.AuthToken != "" {
			req.Header.Set("Authorization", "Basic "+cfg.AuthToken)
		}
	case "bearer":
		token := password
		if token == "" {
			token = cfg.AuthToken
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	case "simple":
		// Simple: parse wsAuthenticationToken as "headerName=headerValue"
		if cfg.AuthToken != "" {
			if idx := strings.Index(cfg.AuthToken, "="); idx > 0 {
				req.Header.Set(cfg.AuthToken[:idx], cfg.AuthToken[idx+1:])
			}
		}
	default:
		// "Nenhum" or empty = no auth
	}
}

// applyCustomHeaders parses semicolon-separated "key=value" pairs and adds them.
func applyCustomHeaders(req *http.Request, customHeader string) {
	if customHeader == "" {
		return
	}
	for _, pair := range strings.Split(customHeader, ";") {
		pair = strings.TrimSpace(pair)
		if idx := strings.Index(pair, "="); idx > 0 {
			req.Header.Set(strings.TrimSpace(pair[:idx]), strings.TrimSpace(pair[idx+1:]))
		}
	}
}

// fetchCredential retrieves and decrypts a credential from the store.
func fetchCredential(ctx context.Context, deps *Deps, execCtx executor.ExecutionContext, credName string) (username, password string, err error) {
	if credName == "" || deps.CredentialRepo == nil {
		return "", "", nil
	}
	schema := schemaFor(deps, execCtx)
	cp := clientPrefix(execCtx)

	cred, err := deps.CredentialRepo.GetByName(ctx, schema, cp, credName)
	if err != nil {
		return "", "", fmt.Errorf("credential %q: %w", credName, err)
	}

	plainPwd, err := crypto.Decrypt(cred.Password, deps.CryptoPasswd)
	if err != nil {
		return "", "", fmt.Errorf("credential %q decrypt: %w", credName, err)
	}

	return cred.Username, plainPwd, nil
}

// doHTTP executes an HTTP request and returns the response body as a string.
// If ignoreException is true, HTTP errors are returned as structured error output
// instead of propagating the error.
func doHTTP(ctx context.Context, client *http.Client, req *http.Request, ignoreException bool) (string, error) {
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		if ignoreException {
			return fmt.Sprintf(`{"error":"%s"}`, err.Error()), nil
		}
		return "", fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		if ignoreException {
			return fmt.Sprintf(`{"error":"read body: %s"}`, err.Error()), nil
		}
		return "", fmt.Errorf("read body: %w", err)
	}

	if resp.StatusCode >= 400 {
		if ignoreException {
			return fmt.Sprintf(`{"status":%d,"error":%q}`, resp.StatusCode, string(body)), nil
		}
		return "", fmt.Errorf("http %d: %s", resp.StatusCode, string(body))
	}

	return string(body), nil
}

// ---------------------------------------------------------------------------
// WebServiceRestAction
// ---------------------------------------------------------------------------

type webServiceRestAction struct {
	deps *Deps
}

func (a *webServiceRestAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg httpActionConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("WebServiceRestAction: bad config: %w", err)
	}

	username, password, err := fetchCredential(ctx, a.deps, execCtx, cfg.CredentialName)
	if err != nil {
		if cfg.IgnoreException {
			return fmt.Sprintf(`{"error":%q}`, err.Error()), nil
		}
		return nil, fmt.Errorf("WebServiceRestAction: %w", err)
	}

	method := strings.ToUpper(cfg.Method)
	if method == "" {
		method = "GET"
	}

	var bodyReader io.Reader
	if cfg.Content != "" {
		bodyReader = strings.NewReader(cfg.Content)
	}

	req, err := http.NewRequest(method, cfg.URL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("WebServiceRestAction: build request: %w", err)
	}

	if cfg.Content != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	applyAuth(req, &cfg, username, password)
	applyCustomHeaders(req, cfg.CustomHeader)

	client := buildHTTPClient(&cfg)
	result, err := doHTTP(ctx, client, req, cfg.IgnoreException)
	if err != nil {
		return nil, fmt.Errorf("WebServiceRestAction: %w", err)
	}
	return result, nil
}

// ---------------------------------------------------------------------------
// WebServiceSoapAction
// ---------------------------------------------------------------------------

type webServiceSoapAction struct {
	deps *Deps
}

type soapActionConfig struct {
	httpActionConfig
	TagXMLFilter  string `json:"tagXmlFilter"`
	CustomHeaders string `json:"customHeaders"` // also handles deprecated WithCustomHeaders variant
}

func (a *webServiceSoapAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg soapActionConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("WebServiceSoapAction: bad config: %w", err)
	}

	username, password, err := fetchCredential(ctx, a.deps, execCtx, cfg.CredentialName)
	if err != nil {
		if cfg.IgnoreException {
			return fmt.Sprintf(`{"error":%q}`, err.Error()), nil
		}
		return nil, fmt.Errorf("WebServiceSoapAction: %w", err)
	}

	// Wrap content in SOAP envelope.
	soapBody := wrapSOAPEnvelope(cfg.Content)

	method := strings.ToUpper(cfg.Method)
	if method == "" {
		method = "POST"
	}

	req, err := http.NewRequest(method, cfg.URL, strings.NewReader(soapBody))
	if err != nil {
		return nil, fmt.Errorf("WebServiceSoapAction: build request: %w", err)
	}

	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	applyAuth(req, &cfg.httpActionConfig, username, password)
	applyCustomHeaders(req, cfg.CustomHeader)
	applyCustomHeaders(req, cfg.CustomHeaders) // deprecated variant field

	client := buildHTTPClient(&cfg.httpActionConfig)
	result, err := doHTTP(ctx, client, req, cfg.IgnoreException)
	if err != nil {
		return nil, fmt.Errorf("WebServiceSoapAction: %w", err)
	}

	// Extract tag if specified.
	if cfg.TagXMLFilter != "" {
		result = extractXMLTag(result, cfg.TagXMLFilter)
	}

	return result, nil
}

// wrapSOAPEnvelope wraps content in a SOAP 1.1 envelope.
func wrapSOAPEnvelope(body string) string {
	// If body already contains a SOAP envelope, don't double-wrap.
	if strings.Contains(body, "soapenv:Envelope") || strings.Contains(body, "soap:Envelope") {
		return body
	}
	return `<?xml version="1.0" encoding="UTF-8"?>` +
		`<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">` +
		`<soapenv:Header/>` +
		`<soapenv:Body>` + body + `</soapenv:Body>` +
		`</soapenv:Envelope>`
}

// extractXMLTag extracts content between <tag>...</tag> from an XML string.
func extractXMLTag(xml, tag string) string {
	openTag := "<" + tag + ">"
	closeTag := "</" + tag + ">"

	// Also try with namespace prefix.
	start := strings.Index(xml, openTag)
	if start == -1 {
		// Try prefix-agnostic match: find <...tag>
		start = strings.Index(xml, ":"+tag+">")
		if start == -1 {
			return xml // tag not found, return full response
		}
		// Walk back to find the '<'
		for start > 0 && xml[start] != '<' {
			start--
		}
		// Find the matching close tag with same namespace
		nsTag := xml[start+1 : strings.Index(xml[start:], ">")+start]
		closeTag = "</" + nsTag + ">"
		openTag = "<" + nsTag + ">"
	}

	startIdx := strings.Index(xml, openTag)
	if startIdx == -1 {
		return xml
	}
	startContent := startIdx + len(openTag)
	endIdx := strings.Index(xml[startContent:], closeTag)
	if endIdx == -1 {
		return xml
	}
	return xml[startContent : startContent+endIdx]
}

// ---------------------------------------------------------------------------
// GetOAuthTokenAction
// ---------------------------------------------------------------------------

type getOAuthTokenAction struct {
	deps *Deps
}

type oauthActionConfig struct {
	URL                         string `json:"wsUrl"`
	Method                      string `json:"wsMethod"`
	IgnoreException             bool   `json:"ignoreException"`
	CredentialName              string `json:"credentialName"`
	CustomHeader                string `json:"customHeader"`
	ReturnEncoding              string `json:"returnEncoding"`
	RequestBody                 string `json:"requestBody"`
	WayExtractTokenFromResponse string `json:"wayExtractTokenFromResponse"`
	ConnectAndReadTimeout       int    `json:"connectAndReadTimeout"`
	SSLValidation               string `json:"sslValidation"`
}

func (a *getOAuthTokenAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg oauthActionConfig
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("GetOAuthTokenAction: bad config: %w", err)
	}

	// Fetch credential for user/pass substitution.
	username, password, err := fetchCredential(ctx, a.deps, execCtx, cfg.CredentialName)
	if err != nil {
		if cfg.IgnoreException {
			return fmt.Sprintf(`{"error":%q}`, err.Error()), nil
		}
		return nil, fmt.Errorf("GetOAuthTokenAction: %w", err)
	}

	// Replace #CREDENTIAL_USER# and #CREDENTIAL_PASS# in request body.
	body := cfg.RequestBody
	body = strings.ReplaceAll(body, "#CREDENTIAL_USER#", username)
	body = strings.ReplaceAll(body, "#CREDENTIAL_PASS#", password)

	method := strings.ToUpper(cfg.Method)
	if method == "" {
		method = "POST"
	}

	req, err := http.NewRequest(method, cfg.URL, strings.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("GetOAuthTokenAction: build request: %w", err)
	}

	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	applyCustomHeaders(req, cfg.CustomHeader)

	httpCfg := &httpActionConfig{
		ConnectAndReadTimeout: cfg.ConnectAndReadTimeout,
		SSLValidation:         cfg.SSLValidation,
	}
	client := buildHTTPClient(httpCfg)

	result, err := doHTTP(ctx, client, req, cfg.IgnoreException)
	if err != nil {
		return nil, fmt.Errorf("GetOAuthTokenAction: %w", err)
	}

	// Extract token from response using dot-notation path.
	if cfg.WayExtractTokenFromResponse != "" {
		extracted := extractJSONPath(result, cfg.WayExtractTokenFromResponse)
		if extracted != "" {
			return extracted, nil
		}
	}

	return result, nil
}

// extractJSONPath extracts a value from a JSON string using dot-notation (e.g., "access_token" or "data.token").
func extractJSONPath(jsonStr, path string) string {
	var obj any
	if err := json.Unmarshal([]byte(jsonStr), &obj); err != nil {
		return ""
	}

	parts := strings.Split(path, ".")
	current := obj
	for _, part := range parts {
		m, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current, ok = m[part]
		if !ok {
			return ""
		}
	}

	switch v := current.(type) {
	case string:
		return v
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

// ---------------------------------------------------------------------------
// GetImageFromUrl
// ---------------------------------------------------------------------------

type getImageFromUrlAction struct{}

func (a *getImageFromUrlAction) Execute(ctx context.Context, config json.RawMessage, execCtx executor.ExecutionContext) (any, error) {
	var cfg struct {
		ImageURL       string `json:"stringImageUrl"`
		ImagePrefix    string `json:"stringImagePrefix"`
		ImageExtension string `json:"stringImageExtension"`
		APIURL         string `json:"stringApiUrl"`
		AuthType       string `json:"wsAuthenticationType"`
		AuthToken      string `json:"wsAuthenticationToken"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("GetImageFromUrl: bad config: %w", err)
	}

	if cfg.ImageURL == "" {
		return nil, fmt.Errorf("GetImageFromUrl: stringImageUrl is required")
	}

	req, err := http.NewRequest("GET", cfg.ImageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("GetImageFromUrl: build request: %w", err)
	}

	httpCfg := &httpActionConfig{AuthType: cfg.AuthType, AuthToken: cfg.AuthToken}
	applyAuth(req, httpCfg, "", "")

	client := &http.Client{Timeout: time.Duration(defaultHTTPTimeout) * time.Millisecond}
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("GetImageFromUrl: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("GetImageFromUrl: read body: %w", err)
	}

	// Return base64-encoded image data.
	return base64.StdEncoding.EncodeToString(data), nil
}

// ---------------------------------------------------------------------------
// HeaderOasisSoapAction — generates a WS-Security OASIS header
// ---------------------------------------------------------------------------

type headerOasisSoapAction struct{}

func (a *headerOasisSoapAction) Execute(_ context.Context, config json.RawMessage, _ executor.ExecutionContext) (any, error) {
	var cfg struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(config, &cfg); err != nil {
		return nil, fmt.Errorf("HeaderOasisSoapAction: bad config: %w", err)
	}

	// Generate nonce and timestamp for WS-Security.
	nonce := make([]byte, 16)
	_, _ = io.ReadFull(strings.NewReader(
		time.Now().Format(time.RFC3339Nano)+cfg.Username), nonce)
	nonceB64 := base64.StdEncoding.EncodeToString(nonce)
	created := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")

	header := fmt.Sprintf(
		`<wsse:Security xmlns:wsse="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd" xmlns:wsu="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd">`+
			`<wsse:UsernameToken>`+
			`<wsse:Username>%s</wsse:Username>`+
			`<wsse:Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordText">%s</wsse:Password>`+
			`<wsse:Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">%s</wsse:Nonce>`+
			`<wsu:Created>%s</wsu:Created>`+
			`</wsse:UsernameToken>`+
			`</wsse:Security>`,
		xmlEscapeHTTP(cfg.Username),
		xmlEscapeHTTP(cfg.Password),
		nonceB64,
		created,
	)

	return header, nil
}

// xmlEscapeHTTP escapes XML special characters (reuses same logic as fromto.go).
func xmlEscapeHTTP(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	s = strings.ReplaceAll(s, "'", "&apos;")
	return s
}

// ---------------------------------------------------------------------------
// registerHTTP registers all HTTP-related actions.
// ---------------------------------------------------------------------------

func registerHTTP(r *executor.ActionRegistry, deps *Deps) {
	r.Register(ActionPrefix+"WebServiceRestAction", &webServiceRestAction{deps: deps})
	r.Register(ActionPrefix+"WebServiceSoapAction", &webServiceSoapAction{deps: deps})
	r.Register(ActionPrefix+"WebServiceSoapWithCustomHeadersAction", &webServiceSoapAction{deps: deps}) // deprecated alias
	r.Register(ActionPrefix+"GetOAuthTokenAction", &getOAuthTokenAction{deps: deps})
	r.Register(ActionPrefix+"GetImageFromUrl", &getImageFromUrlAction{})
	r.Register(ActionPrefix+"HeaderOasisSoapAction", &headerOasisSoapAction{})
}
