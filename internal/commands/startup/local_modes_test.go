//go:build !server

// Purpose: Verify local conversation startup resolves real project paths.
// Pattern: CLI boundary tests.
// Usage: go test ./internal/commands/startup.
// Related: internal/commands/startup/parse.go, internal/commands/startup/parse_test.go.
package startup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStartModes(t *testing.T) {
	root := t.TempDir()
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "resume"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, real}, {[]string{root}, real}, {[]string{"resume"}, filepath.Join(real, "resume")},
		{[]string{"missing"}, ""}, {[]string{"--resume"}, ""}, {[]string{root, root}, ""},
	} {
		mode, err := Parse(tc.args, root)
		if (err != nil) != (tc.want == "") || mode.Project != tc.want {
			t.Fatalf("%v: %+v %v", tc.args, mode, err)
		}
	}
}
