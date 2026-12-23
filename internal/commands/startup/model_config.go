// Purpose: Parse the global model command without interpreting a project path or prompt.
// Pattern: CLI boundary.
// Usage: Parse dispatches meca config before conversation flags.
// Related: cmd/meca/model_config.go, internal/diagnostics/catalog/model_config.go.
package startup

import (
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type ModelConfig struct {
	Provider, Model, Endpoint string
	Thinking, Level           string
	Key                       string
}

func parseModelConfig(args []string) (Mode, error) {
	var opts ModelConfig
	flags := flag.NewFlagSet("config", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.Provider, "provider", "", "provider ID")
	flags.StringVar(&opts.Model, "model", "", "serving ID")
	flags.StringVar(&opts.Endpoint, "endpoint", "", "provider base URL")
	flags.StringVar(&opts.Thinking, "thinking", "", "on, off or auto")
	flags.StringVar(&opts.Level, "thinking-level", "", "reasoning effort or auto")
	flags.StringVar(&opts.Key, "api-key", "", "provider key")
	err := flags.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return Mode{Action: Help, Config: &opts}, nil
	}
	// The flag package may include submitted values in errors.
	if err != nil || flags.NArg() != 0 {
		return Mode{}, fault.New(catalog.InvalidArgument, catalog.ModelConfigInvalid)
	}
	flags.Visit(func(f *flag.Flag) {
		if strings.TrimSpace(f.Value.String()) == "" {
			err = fault.New(catalog.InvalidArgument, catalog.ModelConfigInvalid)
		}
	})
	if err != nil {
		return Mode{}, err
	}
	opts.Thinking = strings.ToLower(opts.Thinking)
	switch opts.Thinking {
	case "", "on":
	case "auto", "off":
		if opts.Level != "" && opts.Level != "auto" {
			return Mode{}, fault.New(catalog.InvalidArgument, catalog.ModelConfigThinking)
		}
	default:
		return Mode{}, fault.New(catalog.InvalidArgument, catalog.ModelConfigThinking)
	}
	return Mode{Config: &opts}, nil
}
