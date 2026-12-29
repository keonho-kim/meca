// Purpose: Verify configuration persistence, file protection and setting validation.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/config.
// Related: internal/config/config.go, internal/config/settings.go, internal/provider/connection/context.go.
package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/keonho-kim/meca/internal/filemeta"
)

func TestPrivateConfigurationRoundTrip(t *testing.T) {
	directory := filepath.Join(t.TempDir(), ".meca")
	configuration, err := Load(directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(directory, configuration); err != nil {
		t.Fatal(err)
	}
	restored, err := Load(directory)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(configuration, restored); diff != "" {
		t.Fatalf("configuration round trip (-want +got):\n%s", diff)
	}
	info, err := os.Stat(filepath.Join(directory, Filename))
	if err != nil {
		t.Fatal(err)
	}
	if !filemeta.Private(filepath.Join(directory, Filename), info) {
		t.Fatalf("configuration permissions: %v", info.Mode())
	}
}

func TestLoadRejectsInvalidSettingsWithoutChangingFile(t *testing.T) {
	for _, original := range []string{
		"[ui]\ninput_max_lines=20\n",
		"unexpected=true\n",
		"[compaction]\nunrecognized_option=16384\n",
	} {
		directory := t.TempDir()
		path := filepath.Join(directory, Filename)
		if err := os.WriteFile(path, []byte(original), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(directory); err == nil {
			t.Fatalf("accepted invalid configuration: %q", original)
		}
		if body, err := os.ReadFile(path); err != nil || string(body) != original {
			t.Fatalf("loading changed the existing configuration: %v", err)
		}
	}
}

func TestContextLengthConfiguration(t *testing.T) {
	c := Defaults()
	if c.ContextLength != 0 {
		t.Fatal("wrong context default")
	}
	dir := t.TempDir()
	for _, tokens := range []int{131072, 262144, 0} {
		c.ContextLength = tokens
		if err := Save(dir, c); err != nil {
			t.Fatal(err)
		}
		loaded, err := Load(dir)
		if err != nil || loaded.ContextLength != tokens {
			t.Fatalf("context=%d want=%d err=%v", loaded.ContextLength, tokens, err)
		}
	}
	for _, invalid := range []int{1023, -1, 1<<30 + 1} {
		c.ContextLength = invalid
		if err := Save(dir, c); err == nil {
			t.Fatalf("accepted %d", invalid)
		}
	}
}

func TestThinkingPreference(t *testing.T) {
	directory := t.TempDir()
	on, off := true, false
	for _, choice := range []*bool{nil, &on, &off, nil} {
		current := Defaults()
		current.Thinking = choice
		if err := Save(directory, current); err != nil {
			t.Fatal(err)
		}
		loaded, err := Load(directory)
		if err != nil {
			t.Fatal(err)
		}
		if (loaded.Thinking == nil) != (choice == nil) || choice != nil && *loaded.Thinking != *choice {
			t.Fatalf("choice=%v loaded=%v", choice, loaded.Thinking)
		}
	}
}

func TestLanguageConfiguration(t *testing.T) {
	for _, value := range []string{"auto", "ko", "en", "zh-CN", "ja", "fr", "de", "es", "pt-BR"} {
		t.Run(value, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, Filename), []byte("language = \""+value+"\"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			configuration, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			if err := Save(root, configuration); err != nil {
				t.Fatal(err)
			}
			body, err := os.ReadFile(filepath.Join(root, Filename))
			if err != nil || !strings.Contains(string(body), "language = '"+value+"'") {
				t.Fatalf("language not persisted: %s, %v", body, err)
			}
		})
	}
	for _, value := range []string{"", "kr", "it", "EN", "zh-TW", "pt-PT"} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, Filename), []byte("language = \""+value+"\"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(root); err == nil {
			t.Fatalf("unsupported language accepted: %q", value)
		}
	}
}
