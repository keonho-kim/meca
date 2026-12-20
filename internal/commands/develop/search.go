// Purpose: Parse scoped search arguments and display matching installed reference sections.
// Pattern: CLI adapter with a shared installation lease.
// Usage: cmd/meca dispatches develop before conversation initialization.
// Related: internal/commands/startup/parse.go, internal/skills/search/search.go, internal/config/statefs/lease_unix.go.
package develop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/commands/install"
	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/redaction"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
)

func Run(ctx context.Context, home string, args []string, stdout io.Writer) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	scope := ""
	if len(args) >= 2 && args[0] == "--skill" {
		scope = args[1]
		if !strings.Contains(scope, ":") {
			scope = "meca:" + scope
		}
		source, name, _ := strings.Cut(scope, ":")
		if source != "project" && source != "shared" && source != "meca" || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\:") {
			return fault.Errorf(diag.DevelopUsage)
		}
		args = args[2:]
	}
	query := strings.TrimSpace(strings.Join(args, " "))
	if query == "" || strings.HasPrefix(query, "-") {
		return fault.Errorf(diag.DevelopUsage)
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	lease, err := statefs.Lease(root, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	if err := install.CheckReady(home); err != nil {
		return err
	}
	if _, err := root.Stat(".meca/skills"); err != nil {
		return fault.Errorf(diag.DevelopSearchUnavailable, filepath.Join(home, ".meca/skills"), err)
	}
	project, err := os.Getwd()
	if err != nil {
		return err
	}
	boundary, err := filesystem.New(project, home, filepath.Join(home, ".meca"))
	if err != nil {
		return err
	}
	var mask redaction.Registry
	reader := skills.New(project, home, skills.Options{Redact: mask.Redact, Check: boundary.SkillTarget})
	matches, err := reader.Search(ctx, scope, query)
	if err != nil {
		return fault.Errorf(diag.DevelopSearchFailed, err)
	}
	if len(matches) == 0 {
		_, err = fmt.Fprintln(stdout, "No matching reference. Try shorter keywords.")
		return err
	}
	for _, m := range matches {
		if err := ctx.Err(); err != nil {
			return err
		}
		suffix := ""
		if m.Excerpt != "" {
			suffix = " — " + m.Excerpt
		}
		if _, err := fmt.Fprintf(stdout, "%s %s: %s%s\n", m.ID, m.Path, m.Title, suffix); err != nil {
			return err
		}
	}
	return ctx.Err()
}
