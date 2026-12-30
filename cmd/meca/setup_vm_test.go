//go:build !server

// Purpose: Preserve explicit consent across the macOS VM setup workflow.
// Pattern: Scripted terminal decisions, with no host configuration or keychain access.
// Usage: Run go test ./cmd/meca -run TestVMSetupConsent.
// Related: cmd/meca/setup_vm.go, internal/tools/desktop/vm/contract.go.
package main

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/tools/desktop/vm"
)

func TestVMSetupConsent(t *testing.T) {
	lang := locale.Resolve(t.Context(), config.LanguageEnglish)
	for _, tc := range []struct {
		status       vm.Status
		answer, want string
	}{
		{vm.Status{Phase: "installed"}, "y\n", "create"},
		{vm.Status{Phase: "working"}, "y\n", "refresh"},
		{vm.Status{Phase: "stopped"}, "y\n", "open"},
		{vm.Status{Phase: "permission"}, "n\ny\n", "stop"},
		{vm.Status{Phase: "running"}, "y\n", "stop"},
		{vm.Status{Phase: "ready"}, "n\ny\n", "open"},
		{vm.Status{Phase: "ready"}, "y\n", "enable"},
		{vm.Status{Enabled: true}, "y\n", "disable"},
		{vm.Status{Override: true, Enabled: true}, "y\n", ""},
		{vm.Status{Phase: "ready"}, "", ""},
	} {
		var out bytes.Buffer
		got, _, err := vmDecision(bufio.NewReader(strings.NewReader(tc.answer)), &out, lang, tc.status, nil)
		if err != nil || got != tc.want {
			t.Errorf("%+v: got %q, want %q (%v)", tc.status, got, tc.want, err)
		}
	}
	if !vm.Supported {
		return
	}
	for _, key := range []string{"invalid", strings.Repeat("af", 32)} {
		var out bytes.Buffer
		src := []byte(key)
		step, approved, err := vmDecision(bufio.NewReader(strings.NewReader("y\n")), &out, lang, vm.Status{Phase: "needs_setup"}, func() ([]byte, error) { return src, nil })
		if strings.Contains(out.String(), key) || !bytes.Equal(src, make([]byte, len(src))) {
			t.Fatal("key retained or echoed")
		}
		if key == "invalid" {
			if err == nil || step != "" || approved != "" {
				t.Fatal("invalid key accepted")
			}
		} else if err != nil || step != "approve" || approved != key {
			t.Fatal("approval skipped or activated the VM")
		}
	}
}
