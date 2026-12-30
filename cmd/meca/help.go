// Purpose: Present only commands available in the compiled distribution.
// Pattern: Command presentation adapter.
// Usage: Startup's help action calls printHelp before opening application state.
// Related: cmd/meca/main.go, internal/distribution/variants.go, internal/diagnostics/catalog/distribution.go.
package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/distribution"
	"github.com/keonho-kim/meca/internal/locale"
)

func printHelp(out io.Writer, lang locale.Language, model bool) error {
	usage := lang.Text("Usage:")
	if model {
		_, err := fmt.Fprintln(out, usage, catalog.Text(catalog.ModelConfigUsage)+"\n\n"+lang.Text("modelHelp"))
		return err
	}
	var help strings.Builder
	if distribution.Name == distribution.Server {
		fmt.Fprintf(&help, "MECA (server)\n%s %s\n", usage, catalog.Text(catalog.MecaHelpAPI))
	} else {
		fmt.Fprintf(&help, "MECA\n%s %s\n       %s\n", usage, catalog.Text(catalog.MecaHelpCommon), catalog.Text(catalog.ModelConfigUsage))
	}
	if distribution.Name == distribution.Full {
		fmt.Fprintln(&help, catalog.Text(catalog.MecaHelpServer))
	}
	fmt.Fprintln(&help, catalog.Text(catalog.MecaHelpMaintenance, lang.Text("extExperimental"), lang.Text("guideSearch")))
	_, err := io.WriteString(out, help.String())
	return err
}
