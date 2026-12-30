// Purpose: Verify eight interface choices, localized formatting and literal preservation.
// Pattern: Public terminal presentation contracts.
// Usage: go test ./internal/locale -run 'TestInterfaceLanguages|TestLocalizedFormatting'.
// Related: internal/locale/locale.go, internal/locale/preference.go.
package locale

import (
	"errors"
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/commands"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func TestInterfaceLanguages(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	for _, choice := range Choices() {
		if choice.Value == config.LanguageAuto {
			continue
		}
		lang := Resolve(t.Context(), choice.Value)
		label := lang.Text("Interface language")
		if label == "" || (lang != English && label == English.Text("Interface language")) {
			t.Errorf("missing language label for %s", choice.Value)
		}
	}
	if got := English.Text("추론"); got != "추론" {
		t.Fatalf("a non-key literal was translated: %q", got)
	}
}

func TestCommandNamesAreLanguageIndependent(t *testing.T) {
	canonical := commands.Suggestions("!", English.Text)
	for _, choice := range Choices() {
		if choice.Value == config.LanguageAuto {
			continue
		}
		lang := Resolve(t.Context(), choice.Value)
		actual := commands.Suggestions("!", lang.Text)
		if len(actual) != len(canonical) {
			t.Fatalf("%s changed the available commands", choice.Value)
		}
		for index, entry := range actual {
			if entry.Name != canonical[index].Name {
				t.Fatalf("%s renamed %s to %s", choice.Value, canonical[index].Name, entry.Name)
			}
		}
	}
}

func TestLocalizedFormatting(t *testing.T) {
	if got := English.Format("Created %d directories", 1); got != "Created 1 directory" {
		t.Fatal(got)
	}
	de := Resolve(t.Context(), config.LanguageGerman)
	if got := de.Format("%d", int64(9223372036854775807)); got != "9.223.372.036.854.775.807" {
		t.Fatal(got)
	}
	fr := Resolve(t.Context(), config.LanguageFrench)
	if got := fr.Format("Queued (%d)", 1234); !strings.Contains(got, "1\u00a0234") {
		t.Fatal(got)
	}
	if got := fr.Charge(model.TokenUsage{Cost: new(0.012345)}); !strings.Contains(got, "$0,012345") {
		t.Fatal(got)
	}
	if missing, free := English.Amount(nil, false), English.Amount(new(0.0), false); missing == free || English.Amount(new(1e-8), false) == free {
		t.Fatal("missing or small charges displayed as free")
	}
}

func TestLocalizedMessagesKeepOriginals(t *testing.T) {
	for _, option := range Choices()[1:] {
		lang := Resolve(t.Context(), option.Value)
		if lang != English && lang.Text("Monitoring Room") == English.Text("Monitoring Room") {
			t.Fatal("missing native label", option.Value)
		}
		if lang != English && fault.Display(fault.Errorf(catalog.FileviewUTF), lang.Text) == string(catalog.FileviewUTF) {
			t.Fatal("missing preview message", option.Value)
		}
		literal := "New Window"
		if fault.Display(errors.New(literal), lang.Text) != literal || !strings.Contains(lang.Format("installDone", literal), literal) {
			t.Fatal("translated literal", option.Value)
		}
	}
	if !strings.Contains(German.Percent(.125), "12,5") || English.Format("effect_fileRead", 1) != "File read · 1" || English.Format("effect_fileRead", 2) != "File reads · 2" {
		t.Fatal("incorrect count or percentage")
	}
}
