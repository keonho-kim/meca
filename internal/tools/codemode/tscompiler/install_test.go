// Purpose: Verify offline compiler installation and rejection of a modified executable.
// Pattern: Isolated installation and execution test.
// Usage: go test ./internal/tools/codemode/tscompiler
// Related: internal/tools/codemode/tscompiler/install.go, internal/tools/codemode/tscompiler/compile.go.
package tscompiler

import (
	"os"
	"testing"

	"github.com/keonho-kim/meca/internal/testfs"
)

func TestOfflineCompilerRejectsChangedExecutable(t *testing.T) {
	testfs.Home(t, t.TempDir())
	t.Setenv("PATH", "")
	const api = "type MecaTools = {}; type ToolPaths = {};"
	result, err := Compile(t.Context(), "return 1", api)
	if err != nil || result.Js == "" {
		t.Fatal(result, err)
	}
	path, err := compiler.ResolveUser(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteAt([]byte("not a compiler"), 0)
	if closeErr := f.Close(); err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.ResolveUser(t.Context()); err == nil {
		t.Fatal("modified compiler was trusted")
	}
}
