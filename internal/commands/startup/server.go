// Purpose: Parse server transport and network options without activating them in other modes.
// Pattern: Startup boundary.
// Usage: Parse registers and checks these flags before resolving the project directory.
// Related: internal/commands/startup/parse.go, internal/serverapi/network.go.
package startup

import (
	"flag"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/distribution"
)

type ServerOptions struct {
	UI                                            bool
	ExternalHost                                  bool
	Concurrency                                   int
	Protocol, Listen, TokenFile, Certificate, Key string
	Hosts, Origins                                []string
}

func serverFlags(flags *flag.FlagSet, mode *Mode) {
	flags.BoolVar(&mode.Server, "server", false, "serve the selected project without a terminal")
	flags.BoolVar(&mode.Desktop, "desktop", false, "open MECA Desktop")
	o := &mode.ServerOptions
	flags.BoolVar(&o.ExternalHost, "external-host", false, "enable the authenticated external execution host")
	flags.BoolVar(&o.UI, "ui", false, diagcatalog.Text(diagcatalog.UIFlagHelp))
	flags.IntVar(&o.Concurrency, "concurrency", 1, diagcatalog.Text(diagcatalog.ServerConcurrencyHelp))
	flags.StringVar(&o.Protocol, "protocol", "sse", "server transport: sse, socket (WebSocket), grpc")
	flags.StringVar(&o.Listen, "listen", "127.0.0.1:8787", "server TCP address")
	flags.StringVar(&o.TokenFile, "token-file", "", "private bearer-token file; defaults to ~/.meca/server.token")
	flags.StringVar(&o.Certificate, "tls-cert", "", "TLS certificate PEM file")
	flags.StringVar(&o.Key, "tls-key", "", "TLS private-key PEM file")
	flags.Func("allow-host", "additional exact HTTP Host authority; repeatable", func(value string) error {
		o.Hosts = append(o.Hosts, value)
		return nil
	})
	flags.Func("allow-origin", "allowed browser origin (scheme://host:port); repeatable", func(value string) error {
		o.Origins = append(o.Origins, value)
		return nil
	})
}

func checkServerFlags(flags *flag.FlagSet, mode Mode) error {
	serverFlag, uiRequested := false, false
	requested := mode.Server
	flags.Visit(func(f *flag.Flag) {
		uiRequested = uiRequested || f.Name == "ui"
		switch f.Name {
		case "server":
			requested = true
		case "ui", "protocol", "listen", "token-file", "tls-cert", "tls-key", "allow-host", "allow-origin", "concurrency", "external-host":
			serverFlag = true
		}
	})
	if distribution.Name == distribution.TUI && (requested || serverFlag) {
		return faults.New(diagcatalog.FailedPrecondition, diagcatalog.DistributionServerRequired)
	}
	if distribution.Name == distribution.Server {
		if !mode.Server || mode.Print {
			return faults.New(diagcatalog.FailedPrecondition, diagcatalog.DistributionServerOnly)
		}
		if uiRequested {
			return faults.New(diagcatalog.FailedPrecondition, diagcatalog.DistributionUIFullRequired)
		}
	}
	if !mode.Server && serverFlag {
		return faults.Errorf(diagcatalog.StartupServerOptionsRequireServer)
	}
	if !mode.Server {
		return nil
	}
	if mode.ServerOptions.Concurrency < 1 {
		return faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerConcurrencyRange)
	}
	if mode.Print {
		return faults.Errorf(diagcatalog.StartupServerCannotBeCombinedWithOneShot)
	}
	switch mode.ServerOptions.Protocol {
	case "sse", "socket", "grpc":
	default:
		return faults.Errorf(diagcatalog.StartupProtocolMustBeSseSocketOrGrpc)
	}
	if (mode.ServerOptions.Certificate == "") != (mode.ServerOptions.Key == "") {
		return faults.Errorf(diagcatalog.StartupTlsCertAndTlsKeyMustBe)
	}
	return nil
}
