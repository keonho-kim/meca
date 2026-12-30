// Purpose: Exercise template enrollment and activation without downloading a macOS image.
// Pattern: Provider process fixture with persisted guest state.
// Usage: go test ./internal/tools/desktop/vm on Apple Silicon.
// Related: internal/tools/desktop/vm/template_darwin.go, internal/tools/desktop/environment_darwin_test.go.
package vm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/config/statefs"
)

func TestTemplateRequiresApprovalAndSeparateActivation(t *testing.T) {
	if !Supported {
		t.Skip("Apple Silicon only")
	}
	t.Setenv("MECA_DESKTOP", "")
	t.Setenv("AD_SET_IPSW", "not-a-user-option")
	t.Setenv("AD_SET_AGENT_KEY", "never-inherit")
	state := t.TempDir()
	p := managedProvider(state)
	lock, err := statefs.OpenLocked(t.Context(), filepath.Dir(p.dir))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if lock != nil {
			_ = lock.Close()
		}
	})
	if err := os.Mkdir(p.dir, 0700); err != nil {
		t.Fatal(err)
	}
	const fake = `#!/bin/sh
set -eu
test "$2" = meca-base
test "$#" = 2
cd "$AD_SANDBOX_DIR"
case "$1" in
  create) test "$AD_SET_IPSW" = latest; mkdir -p vm/share; echo stopped > phase ;;
  start)
    if test -n "${AD_SET_AGENT_KEY:-}"; then
      test "$(cat phase)" = needs_setup
      printf "approved-v2:%s\n" "$AD_SET_AGENT_KEY" > vm/agent.pub
      echo permission > phase
    else
      test "$AD_SET_WINDOW" = on
      test -s vm/share/meca-setup.sh
      echo needs_setup > phase
    fi ;;
  status) ;;
  stop) echo stopped > phase ;;
  *) exit 1 ;;
esac
printf '{"ok":true,"state":"%s"}\n' "$(cat phase)"
`
	if err := os.WriteFile(filepath.Join(p.dir, "provider.sh"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	transition := func(action, key, want string) {
		t.Helper()
		if !ValidAction(action, key) {
			t.Fatal(action)
		}
		if err := p.apply(t.Context(), lock, action, key); err != nil {
			t.Fatal(action, err)
		}
		if got, err := p.phase(t.Context()); got != want || err != nil {
			t.Fatal(got, err)
		}
	}
	if err := p.apply(t.Context(), lock, "enable", ""); err == nil {
		t.Fatal("activated absent guest")
	}
	transition("create", "", "stopped")
	transition("open", "", "needs_setup")
	transition("approve", strings.Repeat("a", 64), "permission")
	if err := p.apply(t.Context(), lock, "enable", ""); err == nil {
		t.Fatal("activated unverified guest")
	}
	if err := os.WriteFile(filepath.Join(p.sandbox, "setup_done"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	transition("stop", "", "ready")
	if Mode(state) != "" {
		t.Fatal("setup started routing work")
	}
	transition("enable", "", "ready")
	if Mode(state) != managedMode {
		t.Fatal("activation did not select the guest")
	}
	t.Setenv("MECA_DESKTOP", "off")
	if Mode(state) != "off" {
		t.Fatal("ignored explicit override")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	lock = nil
	t.Setenv("MECA_DESKTOP", "")
	if err := Configure(t.Context(), state, "disable", ""); err != nil || Mode(state) != "" || !approved(p.sandbox) {
		t.Fatal("disable must preserve the template", err)
	}
}

func TestCloneRetiresOnlyItsOwnGuest(t *testing.T) {
	if !Supported {
		t.Skip("Apple Silicon only")
	}
	root := t.TempDir()
	p := backend{dir: root, sandbox: filepath.Join(root, "base")}
	if err := os.MkdirAll(filepath.Join(p.sandbox, "vm"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"base/setup_done":   "",
		"base/vm/agent.pub": "approved-v2:" + strings.Repeat("a", 64),
		"provider.sh": `#!/bin/sh
set -eu
case "$2" in meca-*) ;; *) exit 1 ;; esac
dir="$AD_SANDBOX_DIR"
case "$1" in
 create) test "$AD_SET_FROM" = base; mkdir -p "$dir/vm/share"; cp base/vm/agent.pub "$dir/vm/"; touch "$dir/setup_done"; state=stopped ;;
 start) test ! -f fail; state=running ;;
 stop) touch "$dir/stopped"; state=stopped ;;
 rm) test -f "$dir/stopped"; state=stopped ;;
 exec) test "$3" = -- && test "$4" = list-apps; exit ;;
 *) exit 1 ;;
esac
printf '{"ok":true,"state":"%s"}\n' "$state"
`,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	g, err := p.clone(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Command(t.Context(), "list-apps").Run(); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fail"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := p.clone(t.Context()); err == nil {
		t.Fatal("accepted a failed boot")
	}
	if clones, err := filepath.Glob(filepath.Join(root, "meca-*")); err != nil || len(clones) > 0 || !approved(p.sandbox) {
		t.Fatal("clone cleanup changed the base or left files behind", clones, err)
	}
}

func TestBrokenProviderNeverFallsBackToHost(t *testing.T) {
	if !Supported {
		t.Skip("Apple Silicon only")
	}
	t.Setenv("MECA_DESKTOP", "")
	state := t.TempDir()
	p := provider(state)
	base := filepath.Dir(p.dir)
	if err := os.MkdirAll(p.dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"provider.sh", "build/vmhost", "build/agent-desktop-guest.app/Contents/MacOS/agent-desktop-guest"} {
		path := filepath.Join(p.dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("invalid installation"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(base, "enabled"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if mode := Mode(state); mode != managedMode {
		t.Fatal("unavailable guest silently selected host")
	}
	if status := Inspect(ctx, state); !status.Enabled || status.Phase != "unavailable" {
		t.Fatal("misleading VM state", status)
	}
	if err := Install(ctx, state); err == nil {
		t.Fatal("unverified provider reused")
	}
	if err := Configure(ctx, state, "enable", ""); err == nil {
		t.Fatal("unverified extension enabled")
	}
	if _, err := Start(ctx, state, managedMode); err == nil {
		t.Fatal("unverified guest started")
	}
	if err := Configure(ctx, state, "disable", ""); err != nil || Mode(state) != "" {
		t.Fatal("cannot disable broken installation", err)
	}
}
