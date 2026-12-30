//go:build !tui

// Purpose: Compose multi-workspace serving with shared process budgets and optional UI.
// Pattern: Composition root.
// Usage: main runs meca --server [--ui] with the selected protocol.
// Related: cmd/meca/server_resources.go, internal/serverapi/network.go, cmd/meca/server_ui.go.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/keonho-kim/meca/internal/commands/extensions"
	"github.com/keonho-kim/meca/internal/commands/server"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/host"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/runtime/launch"
	"github.com/keonho-kim/meca/internal/runtime/receipt"
	"github.com/keonho-kim/meca/internal/runtime/surface"
	"github.com/keonho-kim/meca/internal/serverapi"
	"github.com/keonho-kim/meca/internal/serverapi/detail"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

type desktopHost struct {
	languageChanged func(context.Context, config.Language)
	monitor         serverapi.Monitor
	access          serverapi.Desktop
	offer           func() (bool, error)
	finished        func(receipt.Task)
	pick            func(context.Context) (string, error)
	ready           func(func(bool) string, func() int)
}

func runServer(ctx context.Context, mode startup.Mode, cfg config.Config, home string, vault *credentials.Vault, sessions *sqlite.Sessions, web *browser.Engine) (err error) {
	return serve(ctx, mode, cfg, home, vault, sessions, web, nil)
}

func serve(ctx context.Context, mode startup.Mode, cfg config.Config, home string, vault *credentials.Vault, sessions *sqlite.Sessions, web *browser.Engine, shell *desktopHost) (err error) {
	state := vault.State
	canonical, canonicalErr := filesystem.Canonical(mode.Project)
	if canonicalErr != nil {
		return canonicalErr
	}
	mode.Project = canonical
	o := mode.ServerOptions
	// Keep a separate desktop lease even when a Linux session bus is unavailable.
	if shell != nil {
		o.TokenFile = filepath.Join(state, "desktop")
	} else if o.TokenFile == "" {
		o.TokenFile = filepath.Join(state, "server.token")
	}
	tokenLease, leaseErr := serverapi.LeaseTokenFile(o.TokenFile)
	if leaseErr != nil {
		return leaseErr
	}
	defer func() { err = errors.Join(err, tokenLease.Close()) }()
	options := serverapi.Options{Protocol: o.Protocol, Listen: o.Listen, Certificate: o.Certificate, Key: o.Key, Hosts: o.Hosts, Origins: o.Origins}
	pickFolder, err := configureUI(&options, o.UI)
	if err != nil {
		return err
	}
	ctx = diagnostics.WithRedactor(ctx, vault.Redact)
	pages := detail.NewCache()
	defer func() { err = errors.Join(err, pages.Close()) }()
	var current atomic.Value
	current.Store(cfg)
	snapshot := func() config.Config { return current.Load().(config.Config) }
	var configMu sync.Mutex
	update := func(ctx context.Context, apply func(*config.Config)) (config.Config, error) {
		configMu.Lock()
		defer configMu.Unlock()
		next, err := config.Update(ctx, state, apply)
		if err == nil {
			prior := snapshot().Language
			current.Store(next)
			if shell != nil && shell.languageChanged != nil && prior != next.Language {
				shell.languageChanged(ctx, next.Language)
				if shell.monitor != nil {
					shell.monitor.Registry().RefreshRoom()
				}
			}
		}
		return next, err
	}
	var executionHost *host.Registry
	if o.ExternalHost {
		executionHost = host.New()
		defer executionHost.Close()
	}
	attachments := server.NewAttachmentPool()
	boundary, err := filesystem.New(mode.Project, home, state)
	if err != nil {
		return err
	}
	check := func(path string) (string, error) {
		if path == "" {
			path = home
		}
		return boundary.ReadTarget(policy.Expand(mode.Project, home, path))
	}
	feed, capacity, effects := server.NewFeed(), server.NewCapacity(mode.ServerOptions.Concurrency), &workspacegate.Gate{}
	projects := projectDependencies{host: executionHost, browsers: web, home: home, state: state, sessions: sessions, vault: vault, pages: pages, feed: feed, capacity: capacity, effects: effects, attachments: attachments, current: snapshot, update: update}
	if address, parseErr := netip.ParseAddrPort(o.Listen); parseErr == nil && address.Addr().IsLoopback() && o.UI && !o.ExternalHost && len(o.Origins) == 0 && len(o.Hosts) == 0 {
		if shell != nil && shell.monitor != nil {
			projects.views = shell.monitor.Registry()
		} else {
			projects.views = &surface.Registry{}
		}
	}
	if shell != nil {
		projects.onFinished = shell.finished
		pickFolder = shell.pick
	}
	workspaces, err := server.NewWorkspaces(ctx, server.WorkspaceOptions{
		Default: mode.Project, Paths: cfg.Workspaces, Check: check,
		Save: func(ctx context.Context, path string) error {
			_, err := update(ctx, func(value *config.Config) {
				if !slices.Contains(value.Workspaces, path) {
					value.Workspaces = append(value.Workspaces, path)
				}
			})

			return err
		},
		Open: func(ctx context.Context, value server.Workspace) (server.WorkspaceRuntime, error) {
			scoped := mode
			scoped.Project = value.Path
			scoped.Display = value.Path
			if value.Path != mode.Project {
				scoped.Session = ""
			}
			return projects.open(ctx, scoped, value.ID)
		},
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, workspaces.Close()) }()
	application, release, err := workspaces.Acquire(ctx, "")
	if err != nil {
		return err
	}
	defer release()
	if executionHost != nil {
		options.Drain = func() error { release(); return workspaces.Close() }
	}
	token := serverapi.NewToken()
	if err := vault.Remember(token); err != nil {
		return err
	}
	api := &serverapi.API{Views: projects.views, UsageReport: sessions.UsageReport, Host: executionHost, PickFolder: pickFolder, ScopeID: application.State().Workspace, Service: application, Workspaces: workspaces, Remember: vault.Remember, Redact: vault.Redact, RedactRange: vault.RedactRange, NewMask: vault.NewChunkMask, RedactPreview: func(text string) string { return vault.NewStreamMask()(text, true) }, RedactionVersion: vault.RedactionVersion, Details: pages}
	var tickets launch.Tickets
	if o.UI {
		api.ClaimLaunch = tickets.Claim
	}
	if shell != nil {
		api.Desktop = shell.access
		api.Monitor = shell.monitor
		api.Extensions = &extensions.Manager{State: state, Claim: shell.offer}
		return serverapi.ListenAndServe(ctx, api, token, options, func(address string) {
			shell.ready(func(native bool) string { return tickets.URL(address, native) }, capacity.Active)
		})
	}
	serveCtx, cancelServer := context.WithCancel(ctx)
	defer cancelServer()
	var startupErr error
	err = serverapi.ListenAndServe(serveCtx, api, token, options, func(address string) {
		if publishErr := serverapi.PublishToken(o.TokenFile, token); publishErr != nil {
			startupErr = publishErr
			cancelServer()
			return
		}
		diagnostics.Log(ctx, diag.ServerListening, "component", "server", "protocol", o.Protocol, "listen", address)
		// An interactive local WebUI only needs a one-use link. Keep the normal
		// token handoff for API clients, remote servers and redirected output.
		var outputErr error
		local := false
		if o.UI {
			local, outputErr = announceUI(ctx, address, func() string { return tickets.URL(address, false) })
		}
		if !local {
			_, outputErr = fmt.Fprintln(os.Stdout, diag.Text(diag.ServerTokenReady, token))
			if outputErr == nil && o.UI {
				_, outputErr = fmt.Fprintln(os.Stdout, diag.Text(diag.UIReady, address+"/ui/"))
			}
		}
		if outputErr != nil {
			// Report the failed handoff separately from its OS-specific I/O cause.
			diagnostics.Log(ctx, diag.ResponseDeliveryFailed, "error_code", diag.DeliveryFailed)
			startupErr = fault.New(diag.DeliveryFailed, diag.ServerStartupOutputFailed, outputErr)
			cancelServer()
		}
	})
	return errors.Join(err, startupErr)
}
