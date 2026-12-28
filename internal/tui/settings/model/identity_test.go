// Purpose: Verify configured and server context limits remain distinct in model information.
// Pattern: Presentation contract test.
// Usage: go test ./internal/tui/settings/model.
// Related: internal/tui/settings/model/identity.go.
package model

import (
	"strings"
	"testing"

	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/identity"
	"github.com/keonho-kim/meca/internal/tui/locale"
)

func TestIdentityContextBudgets(t *testing.T) {
	selected := connection.Selection{Model: "alias", Details: &connection.ModelInfo{ID: "alias", ContextWindow: 8192}}
	text := strings.Join(identityLines(selected, 262144, func(s string) string { return s }, locale.Korean), "\n")
	for _, want := range []string{"설정 컨텍스트 예산: 262,144", "적용 컨텍스트 예산: 8,192", "서빙 컨텍스트 한도: 8,192"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	conn, err := connection.New(connection.LMStudio, "http://localhost:1234")
	if err != nil {
		t.Fatal(err)
	}
	selected.Connection = conn
	selected.Details.ContextWindow = 0
	form := New(selected)
	defer form.Close(nil)
	display := form.Display(80, 24, 0, locale.Korean, func(s string) string { return s }, false)
	if display.Budget != locale.Korean.Text("Unknown") {
		t.Fatalf("unloaded context: %s", display.Budget)
	}
}

func TestIdentityControlRegistrationDoesNotClaimDiagnosticSuccess(t *testing.T) {
	selected := connection.Selection{Model: "Ornith-1.5-35B-A3B", ThinkingSupported: true, Identity: &identity.Report{}}
	for _, lang := range []locale.Language{locale.Korean, locale.English} {
		text := strings.Join(identityLines(selected, 262144, func(s string) string { return s }, lang), "\n")
		if !strings.Contains(text, lang.Text("Available through server metadata / provider API")) || strings.Contains(text, "연결 진단에서 검증됨") || strings.Contains(text, "Verified by connection diagnostics") {
			t.Fatal(text)
		}
	}
}
