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

	"github.com/keonho-kim/meca/internal/commands/install"
	"github.com/keonho-kim/meca/internal/commands/startup"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/distribution"
	"github.com/keonho-kim/meca/internal/storage/capacity"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/desktop"
)

func maintenance(ctx context.Context, mode startup.Mode, home string) error {
	if mode.Action == startup.Upgrade {
		return upgradeCurrent(ctx, home)
	}
	if mode.Action == startup.Uninstall {
		if err := install.Uninstall(ctx, home); err != nil {
			return err
		}
		fmt.Fprintln(os.Stdout, "MECA 삭제 완료: 설치 실행 파일, PATH 등록, 저장 데이터와 인증정보를 정리했습니다.")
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
			fmt.Fprintf(os.Stdout, "Sessions inspected: %d, migrated: %d\n", summary.Inspected, summary.Migrated)
			return err
		}
	}
	var extensionMessage string
	if mode.BrowserExtension || mode.DesktopExtension {
		if err := startup.CheckAgentUser(os.Geteuid()); err != nil {
			return err
		}
		options.PrepareExtension = func(ctx context.Context, state string) error {
			if mode.DesktopExtension {
				path, err := desktop.Install(ctx, state)
				if err != nil {
					return err
				}
				extensionMessage = diag.Text(diag.DesktopInstalled, path)
				if !mode.BrowserExtension {
					return nil
				}
				extensionMessage += "\n"
			}
			fmt.Fprintln(os.Stderr, diag.Text(diag.BrowserInstallPreparing))
			paths, err := browser.PrepareAndCheck(ctx, state)
			if err == nil {
				extensionMessage += diag.Text(diag.BrowserInstallReady, paths.Agent, paths.Browser)
			}
			return err
		}
	}
	result, err := install.Install(ctx, options)
	if result.Binary != "" {
		fmt.Fprintln(os.Stdout, "MECA 설치 완료:", result.Binary)
	}
	if err != nil {
		return err
	}
	if extensionMessage != "" {
		if _, err := fmt.Fprintln(os.Stdout, extensionMessage); err != nil {
			return err
		}
	}
	switch {
	case distribution.Name == distribution.Server:
		_, err = fmt.Fprintf(os.Stdout, "API 서버 시작: %s [path] --server\n", result.Binary)
	case result.ManualPath:
		_, err = fmt.Fprintf(os.Stdout, "사용자 프로필과 설치 위치가 달라 PATH를 변경하지 않았습니다. 다음 경로로 실행하세요.\n%s\n", result.Binary)
	case result.PathMissing:
		_, err = fmt.Fprintln(os.Stdout, "새 터미널에서 meca를 실행하세요.")
	default:
		_, err = fmt.Fprintln(os.Stdout, "meca 명령으로 시작하세요.")
	}
	return err
}
