// Purpose: Parse an explicit list of optional runtimes or request the terminal picker.
// Pattern: Installation argument boundary, independent of terminal and filesystem state.
// Usage: Parse hands off only the arguments following install.
// Related: internal/commands/extensions/extensions.go, cmd/meca/install.go.
package startup

import (
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/commands/extensions"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func parseInstall(args []string) (Mode, error) {
	m := Mode{Action: Install, PromptExtensions: len(args) == 0}
	invalid := func() (Mode, error) { return Mode{}, fault.Errorf(diag.StartupUsageMecaInstall) }
	for len(args) > 0 {
		flag, value, assigned := strings.Cut(args[0], "=")
		args = args[1:]
		switch flag {
		case "-h", "--help", "-help":
			return Mode{Action: Help}, nil
		case "--migrate-sessions", "-migrate-sessions":
			m.MigrateSessions = true
			if assigned {
				on, err := strconv.ParseBool(value)
				if err != nil {
					return invalid()
				}
				m.MigrateSessions = on
			}
		case "--ext", "-ext":
			before := len(m.Extensions)
			if assigned {
				m.Extensions = append(m.Extensions, value)
			}
			for len(args) > 0 && !strings.HasPrefix(args[0], "-") {
				m.Extensions = append(m.Extensions, args[0])
				args = args[1:]
			}
			if before == len(m.Extensions) || !extensions.Valid(m.Extensions) {
				return invalid()
			}
		default:
			return invalid()
		}
	}
	return m, nil
}

func parseSetup(args []string) (Mode, error) {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		return Mode{Action: Help}, nil
	}
	if len(args) != 1 || args[0] != extensions.MacOSVM {
		return Mode{}, fault.Errorf(diag.DesktopVMSetup)
	}
	if !extensions.Valid(args) {
		return Mode{}, fault.Errorf(diag.DesktopVMInstall)
	}
	return Mode{Action: Setup}, nil
}
