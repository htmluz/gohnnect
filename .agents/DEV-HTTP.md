# Development Guide — HTTP Layer

Canonical rules for routing, authentication, tenant resolution, and response format.

---

## Router

Use **`net/http` standard library only**. No third-party routers. Go 1.22+ `http.ServeMux` supports method and path-parameter routing natively — this is sufficient.

Route registration pattern:
```go
mux := http.NewServeMux()
mux.HandleFunc("POST /{clientPrefix}/workflows", handler.CreateWorkflow)
mux.HandleFunc("GET /{clientPrefix}/workflows/{workflowName}", handler.GetWorkflow)
// etc.
```

Path parameters are read via `r.PathValue("paramName")` (Go 1.22+).

---

## Authentication & Tenant Resolution

The platform has two distinct authentication surfaces. They are independent and must not be conflated.

### Surface 1 — Workflow Inbound Auth (per-workflow, user-configured)

This is the auth that workflow owners configure for their own REST endpoints.
It is defined on the `RestStarterAction` node and validated at execution time, not at the API layer.

Supported schemes (from `wsAuthorizationType` field):
- `Nenhum` — no auth, allow all requests
- `Basic` — HTTP Basic, validate against `wsAuthorizationToken` (format `user:pass` or just the token)
- `Bearer` — validate `Authorization: Bearer <token>` against `wsAuthorizationToken`
- `bean` — delegate to the Java sidecar (custom `wsAuthorizationBean` class)

**Current default:** `credentialName` is the preferred mechanism — the workflow references a named credential from the credential store instead of embedding the token inline.

### Surface 2 — Platform Management API Auth (app-level, operator-configured)

This is the auth for workflow CRUD, credentials, parameters, etc.

**Phase 1 (now — implement this):** Static API key via a single HTTP header.

```
X-API-Key: <PLATFORM_API_KEY>
```

- `PLATFORM_API_KEY` env var holds the expected key.
- All management API routes (not `/common/`, not `/{clientPrefix}/{workflowName}` execution, not `/health`) require this header.
- If the header is missing or incorrect → HTTP 401.
- If `PLATFORM_API_KEY` is empty → management API auth is **disabled** (dev/test mode only — log a warning at startup).

**Phase 2 (future — do not implement yet, but keep extensible):** OIDC/OAuth2 via pluggable identity providers (Keycloak, Auth0, LDAP, etc.). The auth middleware must be designed as an interface so Phase 2 can be dropped in without touching handler code:

```go
// internal/middleware/auth.go
type AuthProvider interface {
    // Authenticate validates the request and returns the resolved identity.
    // Returns (identity, nil) on success, (nil, ErrUnauthorized) on failure.
    Authenticate(r *http.Request) (*Identity, error)
}

type Identity struct {
    Username     string
    ClientPrefix string
    Groups       []string // tenant groups this identity has access to
    IsSuperAdmin bool     // true if clientPrefix == "plutao"
}
```

The static API key implementation (`StaticKeyAuthProvider`) is the first concrete implementation.
Future OIDC implementation will be a second concrete `AuthProvider` — injected at startup from config.

### Tenant resolution from `senior-client-prefix` header

For the management API the tenant is resolved from the `senior-client-prefix` header (format `<clientPrefix> <md5-of-username>`). This is done **after** auth — the header provides the tenant scope, not the auth credential.

Tenant `"plutao"` is super-admin and bypasses all tenant checks regardless of `senior-client-groups`.

**Internal no-auth endpoints:**
- Prefix `/common/` — no auth check at all. Used by the Java sidecar at execution time.

**Auth middleware:**
```go
// Middleware chain for management routes:
// 1. AuthProvider.Authenticate(r) → Identity or 401
// 2. Resolve clientPrefix from senior-client-prefix header
// 3. Validate clientPrefix is in Identity.Groups (skip if IsSuperAdmin)
// 4. Inject Identity + clientPrefix into context.Context via typed keys
```

---

## Response Format

All management API responses use JSON. Content-Type is always set explicitly.

Standard error response:
```json
{ "error": "message", "code": "ERROR_CODE" }
```

For `ActionProcessingException` (workflow execution failures):
```json
{
  "actionName": "...",
  "workflowName": "...",
  "logId": "...",
  "clientPrefix": "...",
  "message": "..."
}
```

HTTP status codes:
- `200` — success
- `400` — bad request / `ActionProcessingException`
- `404` — resource not found
- `409` — conflict (duplicate resource)
- `499` — cancelled execution (`CanceledProcessException`)
- `500` — unhandled errors

---

## Workflow Execution Response

The REST workflow response body is the serialized last-action output (or `ReturnActionException` value).
Content-Type auto-detection:
- Valid JSON → `application/json`
- Otherwise → `text/plain`

Status code override: if JSON body contains `{"status": N, "responseStatus": true}`, use `N`.
