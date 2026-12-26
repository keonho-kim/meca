// Purpose: Flag stale explicit invocations in editable prompts without changing them.
// Pattern: Advisory comparison against the public TypeScript surface.
// Usage: Check once against the first capability snapshot, never inspect user content.
// Related: internal/tools/codemode/catalog.go, internal/config/prompts/refresh.go.
package prompt

import (
	"regexp"
	"strings"
)

var invocation = regexp.MustCompile(`\btools\.([a-zA-Z_$][\w$]*(?:\s*\.\s*[a-zA-Z_$][\w$]*)*)\s*\(\s*(?:\{\s*["']?action["']?\s*:\s*["']([\w-]+)["'])?`)

func Conflicts(system, catalog string) bool {
	if strings.Contains(system, "catalog.search(") || strings.Contains(system, "catalog.describe(") {
		return true
	}
	if !strings.Contains(system, "tools.") {
		return false
	}
	_, api, ok := strings.Cut(catalog, "declare const tools: {")
	if !ok {
		return false
	}
	for {
		match := invocation.FindStringSubmatchIndex(system)
		if match == nil {
			return false
		}
		name := system[match[2]:match[3]]
		action := ""
		if match[4] >= 0 {
			action = system[match[4]:match[5]]
		}
		system = system[match[1]:]
		found := false
		for line := range strings.SplitSeq(api, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, name+"(") && !strings.HasPrefix(line, name+":") && !strings.HasPrefix(line, name+"<") {
				continue
			}
			if action == "" || !strings.Contains(line, "action:") || strings.Contains(line, "\""+action+"\"") {
				found = true
				break
			}
		}
		if !found {
			return true
		}
	}
}
