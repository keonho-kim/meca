// Purpose: Keep native helper environments restricted even if no requested variable exists.
// Pattern: Process-boundary behavior test.
// Usage: go test ./internal/platform.
// Related: internal/platform/environment.go.
package platform

import (
	"slices"
	"testing"
)

func TestExplicitChildEnvironment(t *testing.T) {
	t.Setenv("MECA_ENV_SELECTED", "value=1")
	t.Setenv("MECA_ENV_PRIVATE", "private")
	if env := Inherit(nil); env == nil {
		t.Fatal("empty child inherited the parent")
	}
	env := Inherit([]string{"MODE=child"}, "MECA_ENV_SELECTED")
	if !slices.Equal(env, []string{"MODE=child", "MECA_ENV_SELECTED=value=1"}) {
		t.Fatal("unexpected child environment")
	}
}
