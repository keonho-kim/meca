// Purpose: Dispatch installation, upgrade and removal and report completion.
// Pattern: Composition Root.
// Usage: start dispatches maintenance before conversation bootstrap or terminal setup.
// Related: cmd/meca/main.go, cmd/meca/upgrade.go, internal/commands/install/install.go.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/keonho-kim/meca/internal/commands/extensions"
	"github.com/keonho-kim/meca/internal/commands/install"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/distribution"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/storage/capacity"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
)

func maintenance(ctx context.Context, mode startup.Mode, home string) error {
	state := filepath.Join(home, statefs.DirectoryName)
	lang := locale.FromState(ctx, state)
	t := lang.Text
	if mode.Action == startup.Setup {
		if err := startup.CheckAgentUser(os.Geteuid()); err != nil {
			return err
		}
		return setupVM(ctx, state, lang)
	}
	if mode.Action == startup.Upgrade {
		return upgradeCurrent(ctx, home, lang)
	}
	if mode.Action == startup.Uninstall {
		if err := install.Uninstall(ctx, home); err != nil {
			return err
		}
		fmt.Fprintln(os.Stdout, t("removeDone"))
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	options := install.Options{Home: home, Executable: executable, Shell: os.Getenv("SHELL"), Path: os.Getenv("PATH")}
	if mode.MigrateSessions {
		var checked sqlite.MigrationSummary
		options.CheckState = func(ctx context.Context, state string) error {
			if err := capacity.CheckFree(state, 1<<30); err != nil {
				return fault.Errorf(diag.UpgradeSpace, state, err)
			}
			summary, err := sqlite.InspectSessions(ctx, filepath.Join(state, "sessions"))
			checked = summary
			return err
		}
		options.MigrateState = func(ctx context.Context, state string) error {
			summary, err := sqlite.ApplySessionMigrations(ctx, filepath.Join(state, "sessions"), checked)
			fmt.Fprintln(os.Stdout, lang.Format("sessionsMigrated", summary.Inspected, summary.Migrated))
			return err
		}
	}
	if mode.PromptExtensions {
		mode.Extensions, err = chooseExtensions(ctx, home, lang)
		if err != nil {
			return err
		}
	}
	var added extensions.Result
	if len(mode.Extensions) != 0 {
		if err := startup.CheckAgentUser(os.Geteuid()); err != nil {
			return err
		}
		options.PrepareExtension = func(ctx context.Context, state string) error {
			if slices.Contains(mode.Extensions, extensions.Browser) {
				fmt.Fprintln(os.Stderr, t("browserSetup"))
			}
			var cause error
			added, cause = extensions.Install(ctx, state, mode.Extensions)
			return cause
		}
	}
	result, err := install.Install(ctx, options)
	if result.Binary != "" {
		fmt.Fprintln(os.Stdout, lang.Format("installDone", result.Binary))
	}
	if added.BrowserAgent != "" {
		fmt.Fprintln(os.Stdout, lang.Format("browserReady", added.BrowserAgent, added.Chromium))
	}
	if added.DesktopAgent != "" {
		fmt.Fprintln(os.Stdout, lang.Format("desktopReady", added.DesktopAgent))
		if added.VM {
			fmt.Fprintln(os.Stdout, "macOS VM · "+t("extExperimental")+"  →  meca setup macos-vm")
		} else if !slices.Contains(added.Failed, extensions.MacOSVM) {
			status := extensions.Inspect(ctx, filepath.Join(home, statefs.DirectoryName))
			switch status.State(extensions.Desktop) {
			case extensions.Permission:
				fmt.Fprintln(os.Stdout, t("desktopPermission"))
				fmt.Fprintf(os.Stdout, "%q permissions --guide\n", added.DesktopAgent)
			case extensions.Dependencies:
				fmt.Fprintln(os.Stdout, t("Display tools required"))
			case extensions.Disabled:
				fmt.Fprintln(os.Stdout, t("Extension disabled"))
			case extensions.Unavailable:
				fmt.Fprintln(os.Stdout, t("desktopUnavailable"))
			}
		}
	}
	if err != nil {
		return err
	}
	switch {
	case distribution.Name == distribution.Server:
		_, err = fmt.Fprintf(os.Stdout, "%s\n%s [path] --server\n", t("startServer"), result.Binary)
	case result.ManualPath:
		_, err = fmt.Fprintf(os.Stdout, "%s\n%s\n", t("manualPath"), result.Binary)
	case result.PathMissing:
		_, err = fmt.Fprintln(os.Stdout, t("newTerminal"))
	default:
		_, err = fmt.Fprintln(os.Stdout, t("runMeca"))
	}
	return err
}
