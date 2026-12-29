// Purpose: Resolve user paths against a fixed project root and lexical Scope.
// Pattern: Pure Function.
// Usage: File adapters combine these results with os.Root containment checks.
// Related: internal/policy/policy.go, internal/policy/policy_test.go, internal/tools/local.

package policy

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/platform"
)

func Resolve(project, home string, scope Scope, path string) (string, string, error) {
	if _, err := ParseScope(string(scope)); err != nil {
		return "", "", err
	}
	if !filepath.IsAbs(project) || !filepath.IsAbs(home) {
		return "", "", faults.Errorf(diagcatalog.PolicyProjectAndHomeRootsMustBeAbsolute)
	}
	if !platform.ValidTarget(project, path) || len(path) > 4096 || !utf8.ValidString(path) || strings.ContainsRune(path, 0) {
		return "", "", faults.Errorf(diagcatalog.PolicyInvalidPath)
	}
	path = Expand(project, home, path)
	path = filepath.Clean(path)
	if !platform.ValidTarget(project, path) {
		return "", "", faults.Errorf(diagcatalog.PolicyInvalidPath)
	}
	root := project
	if scope == System {
		root = filepath.VolumeName(path) + string(filepath.Separator)
	}
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", "", faults.Errorf(diagcatalog.PolicyAccessDeniedByScope, path)
	}
	return path, relative, nil
}

// Expand resolves home and relative notation only. The caller still checks scope and aliases.
func Expand(project, home, path string) string {
	path = filepath.FromSlash(path)
	if path == "~" {
		path = home
	} else if strings.HasPrefix(path, "~"+string(filepath.Separator)) {
		path = filepath.Join(home, path[2:])
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(project, path)
	}
	return path
}
