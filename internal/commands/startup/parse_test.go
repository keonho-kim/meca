// Purpose: Verify executable argument parsing and project selection.
// Pattern: Behavioral tests.
// Usage: go test ./internal/commands/startup.
// Related: internal/commands/startup/parse.go.
package startup

import (
	"runtime"
	"slices"
	"testing"
)

func TestMaintenanceDoesNotRequireProjectDirectory(t *testing.T) {
	for _, command := range []Action{Install, Uninstall, Upgrade} {
		mode, err := Parse([]string{string(command)}, "/missing/project")
		if err != nil || mode.Action != command || mode.Project != "" {
			t.Fatalf("%s: %+v %v", command, mode, err)
		}
	}
}

func TestDevelopCommandDoesNotRequireProject(t *testing.T) {
	for _, args := range [][]string{
		{"develop", "delayed task queue"},
		{"develop", "delayed", "task", "queue"},
	} {
		mode, err := Parse(args, "/missing/project")
		if err != nil || mode.Action != Develop || !slices.Equal(mode.DevelopArgs, args[1:]) || mode.Project != "" {
			t.Fatalf("develop command was not selected: %+v %v", mode, err)
		}
	}
	mode, err := Parse([]string{"develop", "--help"}, "/missing/project")
	if err != nil || mode.Action != Help {
		t.Fatalf("develop help: %+v %v", mode, err)
	}
	for _, args := range [][]string{{"develop"}, {"develop", " \t "}} {
		if _, err := Parse(args, "/missing/project"); err == nil {
			t.Fatalf("accepted an empty develop query: %v", args)
		}
	}
}

func TestInstallCanRunSessionMigrations(t *testing.T) {
	mode, err := Parse([]string{"install", "--migrate-sessions"}, "/missing/project")
	if err != nil || mode.Action != Install || !mode.MigrateSessions {
		t.Fatalf("migration install: %+v %v", mode, err)
	}
}

func TestUpgradeRejectsArguments(t *testing.T) {
	for _, args := range [][]string{{"upgrade", "extra"}, {"upgrade", "--print"}, {"upgrade", "--server"}} {
		if _, err := Parse(args, "/missing/project"); err == nil {
			t.Fatalf("unsupported upgrade arguments accepted: %v", args)
		}
	}
}

func TestInstallArguments(t *testing.T) {
	onMac := runtime.GOOS == "darwin" && runtime.GOARCH == "arm64"
	for _, args := range [][]string{{"install", "--ext", "browser", "desktop", "macos-vm"}, {"setup", "macos-vm"}} {
		m, err := Parse(args, "/missing/project")
		if (err == nil) != onMac || onMac && m.Action != Action(args[0]) {
			t.Fatal(args, m, err)
		}
	}
	if m, err := Parse([]string{"install"}, "/missing/project"); err != nil || !m.PromptExtensions {
		t.Fatal(m, err)
	}
	if m, err := Parse([]string{"install", "--migrate-sessions"}, "/missing/project"); err != nil || m.PromptExtensions {
		t.Fatal(m, err)
	}
	for _, args := range [][]string{{"install", "--ext", "browser", "desktop"}, {"install", "--ext", "browser", "--ext", "desktop"}, {"install", "--ext=browser", "desktop", "--migrate-sessions"}} {
		if mode, err := Parse(args, "/missing/project"); err != nil || mode.PromptExtensions || !slices.Equal(mode.Extensions, []string{"browser", "desktop"}) {
			t.Fatal(args, mode, err)
		}
	}
	for _, args := range [][]string{{"install", "--ext", "browser"}, {"install", "--ext=browser"}} {
		mode, err := Parse(args, "/missing/project")
		if err != nil || mode.Action != Install || !slices.Equal(mode.Extensions, []string{"browser"}) || mode.Project != "" {
			t.Fatalf("%v: %+v %v", args, mode, err)
		}
	}
	for _, args := range [][]string{
		{"install", "--ext", "desktop", "--ext", "desktop"}, {"install", "extra"}, {"install", "--unknown"}, {"install", "--ext"},
		{"install", "--ext", "browser", "browser"}, {"install", "--ext", "other"}, {"install", "--ext="},
		{"install", "--ext", "browser", "extra"}, {"install", "--ext", "browser", "--ext", "browser"},
	} {
		if _, err := Parse(args, "/missing/project"); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
