//go:build !windows && !server && !tui

// Purpose: Launch a validated local UI address with the desktop URL handler.
// Pattern: Build-selected platform adapter.
// Usage: Called after binding a loopback WebUI.
// Related: cmd/meca/server_ui.go.
package main

import (
	"context"
	"os/exec"
	"runtime"
	"time"
)

func openUI(ctx context.Context, address string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	launch, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return exec.CommandContext(launch, name, address).Run()
}
