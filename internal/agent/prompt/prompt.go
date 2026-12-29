// Purpose: Combine the selected system prompt with project instructions.
// Pattern: Pure Function.
// Usage: The run owner supplies one project instruction snapshot.
// Related: internal/agent/prompt/prompt_test.go, internal/agent/run/start.go, internal/tools/local/instructions.go.
package prompt

import (
	"runtime"
	"strings"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const MaxInstructionsBytes = 16 * 1024 * 1024

func Compose(base, instructions string) (string, error) {
	if err := CheckInstructions(instructions); err != nil {
		return "", err
	}
	if err := CheckTemplate(base); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		base += "\n\nNative Windows host. Use PowerShell and forward slashes in code paths."
	}
	if strings.TrimSpace(instructions) == "" {
		return base, nil
	}
	return base + "\n\nProject instructions from project-root AGENTS.md:\n" + instructions, nil
}

func CheckInstructions(instructions string) error {
	if len(instructions) > MaxInstructionsBytes || !utf8.ValidString(instructions) || strings.ContainsRune(instructions, 0) {
		return faults.Errorf(diagcatalog.PromptProjectAGENTSMdExceedsTheInstructionLimit)
	}
	return nil
}
