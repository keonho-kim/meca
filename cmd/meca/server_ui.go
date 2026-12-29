//go:build !tui && !server

// Purpose: Compose embedded assets and desktop folder selection, then announce the browser UI.
// Pattern: Process presentation adapter.
// Usage: The server ready callback invokes announceUI after the listener is bound.
// Related: cmd/meca/server.go, internal/diagnostics/catalog/server_presentation.go.
package main

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"

	"golang.org/x/term"

	"github.com/keonho-kim/meca/internal/desktop/folderpicker"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/serverapi"
	"github.com/keonho-kim/meca/internal/webui"
)

func configureUI(options *serverapi.Options, enabled bool) (func(context.Context) (string, error), error) {
	if !enabled {
		return nil, nil
	}
	ui, err := webui.New()
	if err != nil {
		return nil, err
	}
	options.UI = ui
	return folderpicker.Pick, nil
}

func announceUI(ctx context.Context, address string, link func() string) (bool, error) {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !net.ParseIP(u.Hostname()).IsLoopback() || !term.IsTerminal(int(os.Stdout.Fd())) {
		return false, nil
	}
	// Separate grants keep the terminal link useful after the automatic launch.
	if _, err := fmt.Fprintln(os.Stdout, diag.Text(diag.UIReady, link())); err != nil {
		return true, err
	}
	if err := openUI(ctx, link()); err != nil && ctx.Err() == nil {
		diagnostics.Log(ctx, diag.BrowserLaunchFailed, "component", "browser", "operation", "open")
	}
	return true, nil
}
