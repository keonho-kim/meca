//go:build !server

// Purpose: Walk the user through macOS template preparation and a separate opt-in.
// Pattern: Resumable terminal dialog over the same transitions as native settings.
// Usage: meca setup macos-vm, never called automatically by installation.
// Related: internal/tools/desktop/vm/template_darwin.go, internal/tui/view/extensions.go.
package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/tools/desktop/vm"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func setupVM(ctx context.Context, state string, lang locale.Language) error {
	fd := int(os.Stdin.Fd())
	input := bufio.NewReader(os.Stdin)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		info := vm.Inspect(ctx, state)
		if !vm.Installed(state) && !info.Enabled {
			return fault.Errorf(diag.DesktopVMSetup)
		}
		fmt.Fprintln(os.Stdout, "macOS VM · "+lang.Text("extExperimental")+"  /  "+view.VMLabel(lang, info))
		if !term.IsTerminal(fd) || !term.IsTerminal(int(os.Stdout.Fd())) {
			return nil
		}
		step, key, err := vmDecision(input, os.Stdout, lang, info, func() ([]byte, error) {
			return term.ReadPassword(fd)
		})
		if err != nil {
			return err
		}
		if step == "" {
			return nil
		}
		if step == "refresh" {
			continue
		}
		if err := vm.Configure(ctx, state, step, key); err != nil {
			return err
		}
		if step == "enable" || step == "disable" {
			fmt.Fprintln(os.Stdout, view.VMLabel(lang, vm.Inspect(ctx, state)))
			return nil
		}
		if step == "stop" && info.Phase != "running" {
			return nil
		}
	}
}

// A prompt can select one transition. Inspection and execution stay with the
// caller, so a refresh or an unanswered prompt never activates the extension.
func vmDecision(input *bufio.Reader, output io.Writer, lang locale.Language, info vm.Status, readKey func() ([]byte, error)) (step, key string, err error) {
	t := lang.Text
	ask := func(label string) bool {
		if _, err := fmt.Fprintf(output, "%s [y/N] ", t(label)); err != nil {
			return false
		}
		reply, err := input.ReadString('\n')
		return err == nil && strings.EqualFold(strings.TrimSpace(reply), "y")
	}
	switch {
	case info.Override:
		return "", "", nil
	case info.Enabled:
		if ask("vmDisable") {
			step = "disable"
		}
	case info.Phase == "installed":
		fmt.Fprintln(output, t("vmIntro"))
		if ask("vmCreate") {
			step = "create"
		}
	case info.Phase == "working":
		fmt.Fprintln(output, t("vmWorking"))
		if ask("vmRefresh") {
			step = "refresh"
		}
	case info.Phase == "stopped":
		fmt.Fprintln(output, t("vmOpenHelp"))
		if ask("vmOpen") {
			step = "open"
		}
	case info.Phase == "needs_setup" || info.Phase == "permission":
		if info.Phase == "needs_setup" {
			fmt.Fprintln(output, t("vmLogin"))
			fmt.Fprintln(output, `sh "/Volumes/My Shared Files/meca-setup.sh"`)
		}
		fmt.Fprintln(output, t("vmAccess"))
		switch {
		case info.Phase == "needs_setup" && ask("vmApprove"):
			if _, err := fmt.Fprint(output, t("vmKey")+" "); err != nil {
				return "", "", err
			}
			raw, err := readKey()
			defer clear(raw)
			fmt.Fprintln(output)
			if err != nil {
				return "", "", err
			}
			key = strings.TrimSpace(string(raw))
			if !vm.ValidAction("approve", key) {
				return "", "", fault.Errorf(diag.DesktopVMKey)
			}
			step = "approve"
		case ask("vmRefresh"):
			step = "refresh"
		case ask("vmStop"):
			step = "stop"
		}
	case info.Phase == "running":
		fmt.Fprintln(output, t("vmVerified"))
		if ask("vmStop") {
			step = "stop"
		}
	case info.Phase == "ready":
		fmt.Fprintln(output, t("vmExplain"))
		if ask("vmEnable") {
			step = "enable"
		} else if ask("vmOpen") {
			step = "open"
		}
	default:
		fmt.Fprintln(output, t("vmBroken"))
		return "", "", fault.Errorf(diag.DesktopVM)
	}
	return step, key, nil
}
