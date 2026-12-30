// Purpose: Wire the upgrade command to authenticated release retrieval and report its observed result.
// Pattern: Composition Root.
// Usage: maintenance dispatches upgrade before session bootstrap or terminal setup.
// Related: cmd/meca/install.go, internal/commands/upgrade/upgrade.go, internal/commands/upgrade/credential.go.
package main

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"github.com/keonho-kim/meca/internal/commands/upgrade"
	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/locale"
)

func upgradeCurrent(ctx context.Context, home string, lang locale.Language) error {
	if runtime.GOOS == "windows" {
		return fault.Errorf(catalog.UpgradeWindowsSource)
	}
	fmt.Fprintln(os.Stdout, lang.Text("upgradeChecking"))
	client, err := upgrade.NewClient(upgrade.Credential(ctx))
	if err != nil {
		return err
	}
	defer client.Close()
	result, err := upgrade.Run(ctx, home, client)
	if err != nil {
		return err
	}
	if result.Report != "" {
		fmt.Fprintln(os.Stdout, result.Report)
	}
	if result.AlreadyCurrent {
		fmt.Fprintln(os.Stdout, lang.Format("upgradeCurrent", result.Version))
	} else {
		fmt.Fprintln(os.Stdout, lang.Format("upgradeDone", result.Version))
	}
	fmt.Fprintln(os.Stdout, lang.Text("upgradePrompts"))
	return nil
}
