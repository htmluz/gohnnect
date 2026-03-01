# Development Guide — Crypto, Events & Export/Import

Canonical rules for encryption, the events subsystem, and export/import endpoints.

---

## Encryption

The `internal/crypto/` package implements encryption/decryption for credentials and parameters at rest. Jasypt compatibility is **not required** — use AES-256-GCM.

```go
// Encrypt encrypts plaintext using the configured algorithm.
func Encrypt(plaintext, password string) (string, error)

// Decrypt decrypts a ciphertext previously encrypted by Encrypt.
func Decrypt(ciphertext, password string) (string, error)
```

The password is read from the `CRYPTO_PASSWD` env var. Internal reads always decrypt; public reads of credentials blank the password field.

---

## Events Subsystem

Every CRUD mutation on workflows, credentials, and parameters MUST emit an `API_OPERATION` event as a fire-and-forget async POST to `POST {SC_URL}/common/events`.

Wire format:
```json
{
  "eventType": "API_OPERATION",
  "clientPrefix": "<clientPrefix>",
  "json": "{\"module\":\"<ResourceName>\",\"id\":\"<resourceId>\",\"username\":\"<lastModifiedBy>\",\"operation\":\"<create|update|delete>\"}"
}
```

Skip if `lastModifiedBy` is empty or the string `"null"`.

Send fire-and-forget in a goroutine. Do not fail the CRUD operation if the event POST fails.

---

## Export / Import

Workflows, credentials, and parameters support encrypted export/import.
Exported blobs are encrypted JSON (using `internal/crypto`). Import endpoint decrypts and upserts.

Endpoints:
- `POST /{client}/workflows/export-item/{workflowName}`
- `POST /{client}/workflows/export-all`
- `POST /{client}/workflows/import-all`
- Same pattern for `/credentials/` and `/parameter/`
