// Purpose: Pass only explicitly requested environment variables to child processes.
// Pattern: Platform environment allowlist with caller-owned keys.
// Usage: Native tools supply their own keys and any fixed environment entries.
// Related: internal/tools/desktop/environment.go, internal/tools/browser/capture.go.
package platform

import "os"

// Inherit never returns nil. A nil exec.Cmd.Env would expose the entire parent environment.
func Inherit(env []string, keys ...string) []string {
	if env == nil {
		env = make([]string, 0, len(keys))
	}
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}
