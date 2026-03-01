package executor

import (
	"fmt"
	"regexp"
	"strings"
)

// tokenPattern matches #key# and #key.subkey# placeholders.
var tokenPattern = regexp.MustCompile(`#([^#]+)#`)

// ResolveTokens replaces all #key# and #key.subkey# tokens in template with
// their corresponding values from ctx. Unknown keys are left as-is.
//
// Supported forms:
//   - #key#         → ctx["key"] serialised to string
//   - #key.subkey#  → ctx["key"].(map)["subkey"] serialised to string
func ResolveTokens(template string, ctx ExecutionContext) string {
	return tokenPattern.ReplaceAllStringFunc(template, func(match string) string {
		// Strip the surrounding #…#.
		inner := match[1 : len(match)-1]

		if dot := strings.IndexByte(inner, '.'); dot != -1 {
			// Two-level lookup: #key.subkey#
			key := inner[:dot]
			subkey := inner[dot+1:]

			val, ok := ctx[key]
			if !ok {
				return match // leave unchanged
			}
			switch m := val.(type) {
			case map[string]any:
				if sv, ok := m[subkey]; ok {
					return stringify(sv)
				}
			case map[string]string:
				if sv, ok := m[subkey]; ok {
					return sv
				}
			case map[string][]string:
				if sv, ok := m[subkey]; ok {
					if len(sv) > 0 {
						return sv[0]
					}
				}
			}
			return match
		}

		// Single-level lookup: #key#
		val, ok := ctx[inner]
		if !ok {
			return match
		}
		return stringify(val)
	})
}

// stringify converts an arbitrary context value to its string representation.
// nil → "", primitives → fmt.Sprintf("%v"), everything else → fmt.Sprintf("%v").
func stringify(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}
