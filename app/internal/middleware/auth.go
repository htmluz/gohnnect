// Package middleware provides HTTP middleware for the platform management API.
package middleware

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// contextKey is a private type for context keys to avoid collisions.
type contextKey int

const (
	keyIdentity     contextKey = iota
	keyClientPrefix contextKey = iota
)

// Identity represents the authenticated caller.
type Identity struct {
	Username     string
	ClientPrefix string
	Groups       []string
	IsSuperAdmin bool // true if clientPrefix == "plutao"
}

// AuthProvider validates incoming requests and returns an Identity.
type AuthProvider interface {
	// Authenticate validates the request.
	// Returns (identity, nil) on success, (nil, ErrUnauthorized) on failure.
	Authenticate(r *http.Request) (*Identity, error)
}

// ErrUnauthorized is returned by AuthProvider when authentication fails.
var ErrUnauthorized = fmt.Errorf("unauthorized")

// IdentityFromContext retrieves the Identity from a request context.
func IdentityFromContext(ctx context.Context) *Identity {
	v, _ := ctx.Value(keyIdentity).(*Identity)
	return v
}

// ClientPrefixFromContext retrieves the resolved clientPrefix from a request context.
func ClientPrefixFromContext(ctx context.Context) string {
	v, _ := ctx.Value(keyClientPrefix).(string)
	return v
}

// Auth returns middleware that authenticates requests using the provided AuthProvider.
// Routes prefixed with /common/ and /health are exempt.
func Auth(provider AuthProvider) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Exempt paths
			if strings.HasPrefix(r.URL.Path, "/common/") || r.URL.Path == "/health" {
				next.ServeHTTP(w, r)
				return
			}

			identity, err := provider.Authenticate(r)
			if err != nil {
				writeError(w, http.StatusUnauthorized, "unauthorized", "AUTH_REQUIRED")
				return
			}

			ctx := context.WithValue(r.Context(), keyIdentity, identity)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// TenantResolution parses the senior-client-prefix header and injects clientPrefix into context.
// Format: "<clientPrefix> <md5-of-username>"
// Tenant "plutao" is super-admin and bypasses group checks.
func TenantResolution() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("senior-client-prefix")
			if header == "" {
				// Try to extract from URL path variable if available
				clientPrefix := r.PathValue("clientPrefix")
				if clientPrefix != "" {
					ctx := context.WithValue(r.Context(), keyClientPrefix, clientPrefix)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			parts := strings.SplitN(header, " ", 2)
			clientPrefix := parts[0]

			ctx := context.WithValue(r.Context(), keyClientPrefix, clientPrefix)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Logger returns middleware that logs each request with method, path, status, and duration.
func Logger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rw, r)
			logger.Info("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rw.status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		})
	}
}

// Recovery returns middleware that recovers from panics and returns HTTP 500.
func Recovery(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if err := recover(); err != nil {
					logger.Error("panic recovered", "error", err, "path", r.URL.Path)
					writeError(w, http.StatusInternalServerError, "internal server error", "INTERNAL_ERROR")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// CORS adds permissive Access-Control headers and handles preflight OPTIONS requests.
// This allows browser-based clients (e.g. the UI served from a file or different origin)
// to call the API without CORS errors.
func CORS() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Chain applies a sequence of middleware to a handler (outermost first).
func Chain(h http.Handler, mw ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mw) - 1; i >= 0; i-- {
		h = mw[i](h)
	}
	return h
}

// responseWriter wraps http.ResponseWriter to capture the status code.
type responseWriter struct {
	http.ResponseWriter
	status int
}

func (rw *responseWriter) WriteHeader(status int) {
	rw.status = status
	rw.ResponseWriter.WriteHeader(status)
}

// writeError writes a standard JSON error response.
func writeError(w http.ResponseWriter, status int, message, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error": message,
		"code":  code,
	})
}

// ---- StaticKeyAuthProvider -------------------------------------------------

// StaticKeyAuthProvider authenticates using a static X-API-Key header.
// If the configured key is empty, all requests are allowed (dev mode).
type StaticKeyAuthProvider struct {
	APIKey string
	logger *slog.Logger
}

// NewStaticKeyAuthProvider creates a StaticKeyAuthProvider.
func NewStaticKeyAuthProvider(apiKey string, logger *slog.Logger) *StaticKeyAuthProvider {
	if apiKey == "" {
		logger.Warn("PLATFORM_API_KEY is not set — management API authentication is DISABLED (dev/test mode only)")
	}
	return &StaticKeyAuthProvider{APIKey: apiKey, logger: logger}
}

// Authenticate checks the X-API-Key header.
func (p *StaticKeyAuthProvider) Authenticate(r *http.Request) (*Identity, error) {
	if p.APIKey == "" {
		// Auth disabled — return a super-admin identity
		return &Identity{Username: "dev", IsSuperAdmin: true}, nil
	}

	key := r.Header.Get("X-API-Key")
	if key == "" {
		key = r.Header.Get("x-api-key")
	}
	if key != p.APIKey {
		return nil, ErrUnauthorized
	}

	// Parse clientPrefix from senior-client-prefix header (format: "<prefix> <md5>")
	header := r.Header.Get("senior-client-prefix")
	clientPrefix := ""
	if header != "" {
		parts := strings.SplitN(header, " ", 2)
		clientPrefix = parts[0]
	}

	isSuperAdmin := clientPrefix == "plutao"

	// Parse groups from senior-client-groups header
	groupsHeader := r.Header.Get("senior-client-groups")
	var groups []string
	if groupsHeader != "" {
		for _, g := range strings.Split(groupsHeader, ",") {
			g = strings.TrimSpace(g)
			if g != "" {
				groups = append(groups, g)
			}
		}
	}

	return &Identity{
		ClientPrefix: clientPrefix,
		Groups:       groups,
		IsSuperAdmin: isSuperAdmin,
	}, nil
}
