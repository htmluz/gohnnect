package db

import (
	"strings"
)

// SchemaFromClientPrefix derives the PostgreSQL schema name from a clientPrefix.
//
// Rules (per DEVELOPMENT.md):
//   - Strip everything from the first '-' onward
//   - Replace '.' with '_'
//   - Lowercase the result
//
// Examples:
//
//	"acme-corp"    → "acme"
//	"foo.bar"      → "foo_bar"
//	"MYORG"        → "myorg"
//	"senior.acme"  → "senior_acme"
func SchemaFromClientPrefix(clientPrefix string) string {
	schema := clientPrefix
	if idx := strings.Index(schema, "-"); idx != -1 {
		schema = schema[:idx]
	}
	schema = strings.ReplaceAll(schema, ".", "_")
	return strings.ToLower(schema)
}
