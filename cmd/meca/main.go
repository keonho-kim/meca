// Purpose: Own shared process startup, state leases and shutdown before build-selected execution.
// Pattern: Composition Root.
// Usage: meca --help lists maintenance, interactive, headless and server invocations.
// Related: cmd/meca/execution_local.go, cmd/meca/execution_server.go, cmd/meca/install.go, internal/commands/startup/parse.go.
package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/keonho-kim/meca/internal/commands/develop"
	"github.com/keonho-kim/meca/internal/commands/install"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/bootstrap"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
)

func main() {
	if handled, code := runClipboardWorker(os.Args); handled {
		os.Exit(code)
	}
	if handled, code := diagnostics.RunStderrRelay(os.Args); handled {
		os.Exit(code)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	output, err := diagnostics.OpenStderr()
	if err != nil {
		cancel()
		os.Exit(1)
	}
	level, levelErr := diagnostics.ParseLevel(os.Getenv("MECA_LOG_LEVEL"))
	sink, err := diagnostics.New(diagnostics.Options{Writer: output, Level: level, Redact: func(value string) string { return value }, Interrupt: output.Close})
	if err != nil {
		_ = output.Close()
		cancel()
		os.Exit(1)
	}
	ctx = diagnostics.WithSink(ctx, sink)
	err = levelErr
	if err == nil {
		err = faults.Guard(func() error { return start(ctx) })
	}
	translate := func(key string) string { return commandLanguage(ctx).Text(key) }
	code := diagnostics.Exit(ctx, output, err, translate)
	if closeErr := sink.Close(); closeErr != nil && code == 0 {
		code = diagnostics.Exit(ctx, output, closeErr, translate)
	}
	_ = output.Close()
	cancel()
	if code != 0 {
		os.Exit(code)
	}
}
func commandLanguage(ctx context.Context) locale.Language {
	home, err := os.UserHomeDir()
	if err != nil {
		return locale.Resolve(ctx, config.LanguageAuto)
	}
	return locale.FromState(ctx, filepath.Join(home, statefs.DirectoryName))
}

func start(ctx context.Context) (err error) {
	started := time.Now()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" && (runtime.GOOS != "windows" || runtime.GOARCH != "amd64") {
		return faults.Errorf(diagcatalog.MecaMECACurrentlySupportsLinuxAndMacOS)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	args := os.Args[1:]
	if desktopBuild && len(args) == 0 {
		home, e := os.UserHomeDir()
		if e != nil {
			return e
		}
		cwd = filepath.Join(home, "MECA")
		if e = os.MkdirAll(cwd, 0700); e != nil {
			return e
		}
		args = []string{"--desktop"}
	}
	mode, err := startup.Parse(args, cwd)
	if err != nil {
		return err
	}
	if mode.Action == startup.Help {
		return printHelp(os.Stdout, commandLanguage(ctx), mode.Config != nil)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return err
	}
	if mode.Action == startup.Develop {
		return develop.Run(ctx, home, mode.DevelopArgs, os.Stdout)
	}
	if mode.Action != "" {
		return maintenance(ctx, mode, home)
	}
	if err := startup.CheckAgentUser(os.Geteuid()); err != nil {
		return err
	}
	if mode.Desktop {
		return startDesktop(ctx, mode, home, started)
	}
	return withRuntime(ctx, mode, home, started, runMode)
}

type executeMode func(context.Context, startup.Mode, config.Config, string, *credentials.Vault, *sqlite.Sessions, *browser.Engine) error

func withRuntime(ctx context.Context, mode startup.Mode, home string, started time.Time, execute executeMode) (err error) {
	lease, err := install.OpenRuntime(home)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	state := lease.State.Name()
	if mode.Config != nil {
		return runModelConfig(ctx, state, *mode.Config, os.Stdout)
	}
	bootstrapStart := time.Now()
	configuration, err := bootstrap.Initialize(ctx, home)
	if err != nil {
		return faults.Errorf(diagcatalog.MecaBootstrapConfiguration, err)
	}
	bootstrapEnd := time.Now()
	var web *browser.Engine
	if !mode.Export && !mode.Diagnose {
		web = browser.NewEngine()
		defer func() { err = errors.Join(err, web.Close()) }()
	}
	vault, err := runtimeVault(state)
	if err != nil {
		return err
	}
	ctx, closeLogs, err := loggingContext(ctx, vault, mode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, closeLogs()) }()
	diagnostics.Phase(ctx, "bootstrap", started)
	if diagnostics.Enabled(ctx, diagcatalog.RuntimePhase) {
		diagnostics.Log(ctx, diagcatalog.RuntimePhase, "phase", "state_open", "duration_ms", bootstrapStart.Sub(started).Milliseconds())
		diagnostics.Log(ctx, diagcatalog.RuntimePhase, "phase", "config_load", "duration_ms", bootstrapEnd.Sub(bootstrapStart).Milliseconds())
		diagnostics.Phase(ctx, "services_ready", bootstrapEnd)
	}
	if !mode.Export {
		stopRotation := vault.StartRotation(ctx)
		defer func() { err = errors.Join(err, stopRotation()) }()
	}
	sessions, err := sqlite.OpenSessions(filepath.Join(state, "sessions"))
	if err != nil {
		return faults.Errorf(diagcatalog.MecaOpenSessionDirectory, err)
	}
	return execute(ctx, mode, configuration, home, vault, sessions, web)
}
