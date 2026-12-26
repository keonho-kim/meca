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
	"github.com/keonho-kim/meca/internal/config/bootstrap"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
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
	code := diagnostics.Exit(ctx, output, err)
	if closeErr := sink.Close(); closeErr != nil && code == 0 {
		code = diagnostics.Exit(ctx, output, closeErr)
	}
	_ = output.Close()
	cancel()
	if code != 0 {
		os.Exit(code)
	}
}
func start(ctx context.Context) (err error) {
	started := time.Now()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return faults.Errorf(diagcatalog.MecaMECACurrentlySupportsLinuxAndMacOS)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	mode, err := startup.Parse(os.Args[1:], cwd)
	if err != nil {
		return err
	}
	if mode.Action == startup.Help && mode.Config != nil {
		return printConfigHelp()
	}
	if mode.Action == startup.Help {
		printHelp()
		return nil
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
	homeRoot, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, homeRoot.Close()) }()
	// This shared identity survives removal of the state directory, so startup
	// cannot race pending key cleanup or create replacement state during it.
	homeLease, err := statefs.Lease(homeRoot, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, homeLease.Close()) }()
	if err := install.CheckReady(home); err != nil {
		return err
	}
	root, err := statefs.Open(filepath.Join(home, statefs.DirectoryName))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	lease, err := statefs.Lease(root, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	if err := install.CheckReady(home); err != nil {
		return err
	}
	state := filepath.Join(home, statefs.DirectoryName)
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
	ctx, closeLogs, err := loggingContext(ctx, state, mode)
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
		stopRotation := (&credentials.Vault{State: state}).StartRotation(ctx)
		defer func() { err = errors.Join(err, stopRotation()) }()
	}
	sessions, err := sqlite.OpenSessions(filepath.Join(state, "sessions"))
	if err != nil {
		return faults.Errorf(diagcatalog.MecaOpenSessionDirectory, err)
	}
	return runMode(ctx, mode, configuration, home, state, sessions, web)
}
