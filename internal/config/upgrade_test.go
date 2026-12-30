// Purpose: Verify explicit upgrade removes the retired setting without changing other configuration values.
// Pattern: Temporary private-state migration tests.
// Usage: go test ./internal/config -run TestUpgrade.
// Related: internal/config/upgrade.go, internal/config/config.go.
package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func upgradeFixture(t *testing.T, body []byte) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := root.WriteFile(Filename, body, 0600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestUpgradeRemovesRetiredExecutionSetting(t *testing.T) {
	root := upgradeFixture(t, []byte("permission = \"all_mighty\"\nlanguage = \"ko\"\ncontext_length = 131072\n[loop]\nmax_model_calls = 20\nmax_seconds = 300\nmax_model_seconds = 123\n"))
	directory := root.Name()
	path := filepath.Join(directory, Filename)
	if _, err := Load(directory); err == nil {
		t.Fatal("ordinary startup accepted a retired setting")
	}
	if err := Upgrade(root); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(directory)
	if err != nil || string(cfg.Language) != "ko" || cfg.ContextLength != 131072 || cfg.Loop.MaxModelSeconds != 123 {
		t.Fatal(cfg.Language, cfg.ContextLength, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(before, []byte("permission")) {
		t.Fatal("retired setting remains")
	}
	if err := Upgrade(root); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil || !info.ModTime().Equal(after.ModTime()) {
		t.Fatal("completed upgrade rewrote the configuration", err)
	}
}
func TestUpgradePreservesUnsupportedConfiguration(t *testing.T) {
	body := []byte("permission = \"default\"\nunknown_current_setting = true\n")
	root := upgradeFixture(t, body)
	path := filepath.Join(root.Name(), Filename)
	if err := Upgrade(root); err == nil {
		t.Fatal("unsupported configuration was rewritten")
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, body) {
		t.Fatal("failed upgrade altered the original", err)
	}
}
