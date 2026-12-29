//go:build !server && !tui

// Purpose: Launch the local WebUI through the registered Windows URL handler.
// Pattern: Build-selected platform adapter.
// Usage: Use a single validated address without invoking cmd.exe.
// Related: cmd/meca/server_ui.go.
package main

import (
	"context"

	"golang.org/x/sys/windows"
)

func openUI(ctx context.Context, address string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	u, err := windows.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, u, nil, nil, windows.SW_SHOWNORMAL)
}
