// Purpose: Parse local commands and conversation startup with a real project directory.
// Pattern: Simple Module (startup boundary).
// Usage: Called by cmd/meca before bootstrap or terminal initialization.
// Related: internal/commands/startup/parse_test.go, cmd/meca/main.go.
package startup

import (
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/work"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/distribution"
)

type Mode struct {
	ImagePaths                         []string
	Config                             *ModelConfig
	Print, Export, Diagnose            bool
	Server, Desktop                    bool
	ServerOptions                      ServerOptions
	MigrateSessions                    bool
	BrowserExtension, DesktopExtension bool
	Execution                          *work.Mode
	Output, Prompt, Session            string
	Action                             Action
	DevelopArgs                        []string
	Project, Display                   string
}

type Action string

const (
	Help      Action = "help"
	Install   Action = "install"
	Uninstall Action = "uninstall"
	Upgrade   Action = "upgrade"
	Develop   Action = "develop"
)

func Parse(args []string, cwd string) (Mode, error) {
	if len(args) > 0 && args[0] == "config" {
		if distribution.Name == distribution.Server {
			return Mode{}, faults.Errorf(diagcatalog.DistributionServerOnly)
		}
		return parseModelConfig(args[1:])
	}
	if len(args) > 0 && args[0] == string(Develop) {
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			return Mode{Action: Help}, nil
		}
		query := strings.Join(args[1:], " ")
		if strings.TrimSpace(query) == "" {
			return Mode{}, faults.Errorf(diagcatalog.DevelopUsage)
		}
		return Mode{Action: Develop, DevelopArgs: args[1:]}, nil
	}
	if len(args) > 0 && args[0] == string(Install) {
		mode := Mode{Action: Install}
		flags := flag.NewFlagSet("meca install", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		flags.BoolVar(&mode.MigrateSessions, "migrate-sessions", false, "upgrade saved session schemas after installation")
		flags.Func("ext", "prepare an optional runtime as part of installation", func(name string) error {
			switch {
			case name == "browser" && !mode.BrowserExtension:
				mode.BrowserExtension = true
			case name == "desktop" && !mode.DesktopExtension:
				mode.DesktopExtension = true
			default:
				return faults.Errorf(diagcatalog.StartupUsageMecaInstall)
			}
			return nil
		})
		if err := flags.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return Mode{Action: Help}, nil
			}
			return Mode{}, err
		}
		if flags.NArg() != 0 {
			return Mode{}, faults.Errorf(diagcatalog.StartupUsageMecaInstall)
		}
		return mode, nil
	}
	if len(args) > 0 && args[0] == string(Upgrade) {
		if len(args) == 1 {
			return Mode{Action: Upgrade}, nil
		}
		if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
			return Mode{Action: Help}, nil
		}
		return Mode{}, faults.Errorf(diagcatalog.StartupUsageMecaUpgrade)
	}
	if len(args) == 1 && args[0] == string(Uninstall) {
		return Mode{Action: Action(args[0])}, nil
	}
	var mode Mode
	path := cwd
	if len(args) > 1 && !strings.HasPrefix(args[0], "-") && strings.HasPrefix(args[1], "-") {
		path, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet("meca", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for _, name := range []string{"p", "print"} {
		flags.BoolVar(&mode.Print, name, false, "run once and print the final response")
	}
	flags.Func("image", "attach a project image to a print request", func(v string) error { mode.ImagePaths = append(mode.ImagePaths, v); return nil })
	flags.Func("mode", "single, team or swarm", func(value string) error {
		for _, candidate := range []work.Mode{work.Single, work.Team, work.Swarm} {
			if strings.EqualFold(value, candidate.String()) {
				mode.Execution = &candidate
				return nil
			}
		}
		return faults.Errorf(diagcatalog.StartupExecutionMode)
	})
	flags.Func("format", "run once with text or JSON Lines output", func(value string) error {
		if value != "text" && value != "json" {
			return faults.Errorf(diagcatalog.StartupOutputFormat)
		}
		mode.Output = value
		return nil
	})
	flags.StringVar(&mode.Session, "session", "", "resume a session ID in this project")
	flags.BoolVar(&mode.Export, "export", false, "export the selected session as JSONL")
	flags.BoolVar(&mode.Diagnose, "diagnose", false, "explicitly diagnose the selected model")
	serverFlags(flags, &mode)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return Mode{Action: Help}, nil
		}
		return Mode{}, faults.Errorf(diagcatalog.StartupUsageConversation, err)
	}
	if mode.Desktop {
		if distribution.Name != distribution.Full || flags.NFlag() != 1 {
			return Mode{}, faults.Errorf(diagcatalog.DesktopUsage)
		}
		mode.Server, mode.ServerOptions.UI = true, true
		mode.ServerOptions.Listen = "127.0.0.1:0"
	}
	if mode.Execution != nil && (mode.Export || mode.Diagnose || mode.Server) {
		return Mode{}, faults.Errorf(diagcatalog.StartupModeRequiresConversation)
	}
	mode.Print = mode.Print || mode.Output != "" || mode.Diagnose || mode.Export
	if len(mode.ImagePaths) > 0 && (!mode.Print || mode.Export || mode.Diagnose || mode.Server) {
		return Mode{}, faults.Errorf(diagcatalog.StartupModeRequiresConversation)
	}
	if mode.Output == "" {
		mode.Output = "text"
	}
	if err := checkServerFlags(flags, mode); err != nil {
		return Mode{}, err
	}
	rest := flags.Args()
	if mode.Print {
		mode.Prompt = strings.Join(rest, " ")
	} else if len(rest) == 1 && rest[0] != "" {
		path = rest[0]
	} else if len(rest) > 0 {
		return Mode{}, faults.Errorf(diagcatalog.StartupExpectedOneProjectPath)
	}
	if mode.Export && (mode.Session == "" || mode.Prompt != "" || mode.Diagnose) {
		return Mode{}, faults.Errorf(diagcatalog.StartupExportRequiresSessionIDAndNoPrompt)
	}
	if mode.Diagnose && mode.Prompt != "" {
		return Mode{}, faults.Errorf(diagcatalog.StartupDiagnoseDoesNotAcceptAPrompt)
	}
	project, display, err := ResolveProject(path, cwd)
	if err != nil {
		return Mode{}, err
	}
	mode.Project, mode.Display = project, display
	return mode, nil
}
