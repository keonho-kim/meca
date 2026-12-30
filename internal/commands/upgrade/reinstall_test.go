//go:build !windows

// Purpose: Verify executable handoff, home selection and identical-release reinstall without building MECA.
// Pattern: Upgrade use-case contract with a small test-owned installer process.
// Usage: go test ./internal/commands/upgrade -run TestUpgradeInstallerHandoff.
// Related: internal/commands/upgrade/upgrade.go, internal/commands/upgrade/installation_test.go.
package upgrade

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/commands/install"
)

func TestUpgradeInstallerHandoff(t *testing.T) {
	const executable = `#!/bin/sh
# Purpose: Record the updater handoff and replace only its isolated test executable.
# Pattern: Subprocess fixture.
# Usage: Run by TestUpgradeInstallerHandoff with a temporary HOME.
# Related: internal/commands/upgrade/reinstall_test.go.
set -eu
[ "$#" -eq 2 ]
[ "$1" = install ]
[ "$2" = --migrate-sessions ]
printf 'install\n' >> "$HOME/.meca/handoffs"
cp "$0" "$HOME/.local/bin/meca"
`
	archive := tarball(t, archiveEntry{name: "meca", content: executable})
	home := upgradeHome(t)
	client := releaseFixture(t, archive, nil, nil)
	for pass, name := range []string{"replacement", "identical"} {
		t.Run(name, func(t *testing.T) {
			result, err := Run(t.Context(), home, client)
			if err != nil || result.Version != "v0.0.20261026" || result.AlreadyCurrent != (pass > 0) {
				t.Fatalf("handoff %d: %+v, %v", pass, result, err)
			}
			body, err := os.ReadFile(install.BinaryPath(home))
			if err != nil || string(body) != executable {
				t.Fatal("installer did not replace the selected home executable", err)
			}
			calls, err := os.ReadFile(filepath.Join(home, ".meca/handoffs"))
			if err != nil || string(calls) != strings.Repeat("install\n", pass+1) {
				t.Fatal("identical release skipped or repeated its installer", string(calls), err)
			}
			assertNoStaging(t, home)
		})
	}
}
