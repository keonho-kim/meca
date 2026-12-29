// Purpose: Install MECA with private credentials, release prompts and skills, and shell PATH registration.
// Pattern: Installation use case.
// Usage: cmd/meca invokes Install for setup and session upgrades.
// Related: internal/commands/install/binary.go, internal/commands/install/shell.go,
// internal/config/credentials/prepare.go, internal/config/bootstrap/bootstrap.go, internal/config/bootstrap/refresh_skills.go.
package install

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/bootstrap"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/tools/codemode/tscompiler"
	"github.com/keonho-kim/meca/internal/tools/codemode/workerd"
	"github.com/keonho-kim/meca/internal/tools/rtk"
	"github.com/keonho-kim/meca/internal/tools/searchbin"
)

type Options struct {
	Home, Executable, Shell, Path string
	// PrepareExtension runs after the base installation succeeds while its state is still leased.
	PrepareExtension func(context.Context, string) error
	// CheckState verifies all target sessions before any release content changes.
	CheckState func(context.Context, string) error
	// MigrateState runs after binary publication while exclusive state leases remain held.
	MigrateState func(context.Context, string) error
}

type Installed struct {
	// Binary is set after the base installation succeeds, even if an extension fails.
	Binary      string
	PathMissing bool
	ManualPath  bool
}

func Install(ctx context.Context, options Options) (result Installed, err error) {
	if err := ctx.Err(); err != nil {
		return result, err
	}
	lease, err := readyState(options.Home, true)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	root, state := lease.Home, lease.State
	previous, err := loadReceipt(root)
	if err != nil {
		return result, err
	}
	if err := checkInstalledBinary(root, previous.Digest); err != nil {
		return result, err
	}
	digest, err := streamBinary(options.Executable, nil)
	if err != nil {
		return result, err
	}
	binary := BinaryPath(options.Home)
	pathMissing := !slices.ContainsFunc(filepath.SplitList(options.Path), func(entry string) bool {
		if runtime.GOOS == "windows" {
			return strings.EqualFold(filepath.Clean(entry), filepath.Dir(binary))
		}
		return entry == filepath.Dir(binary)
	})
	var names []string
	for _, r := range previous.Profiles {
		names = append(names, r.Name)
	}
	manualPath := false
	if pathMissing {
		selected, err := profileNames(root, options.Shell)
		if err != nil {
			return result, err
		}
		manualPath = len(selected) == 0
		for _, name := range selected {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	profiles, err := planProfiles(root, names, previous.Profiles, false)
	if err != nil {
		return result, err
	}
	if options.CheckState != nil {
		if err := options.CheckState(ctx, state.Name()); err != nil {
			return result, err
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := tscompiler.Prepare(ctx, options.Home); err != nil {
		return result, err
	}
	if err := workerd.Prepare(ctx, options.Home); err != nil {
		return result, err
	}
	if err := credentials.Prepare(ctx, state.Name()); err != nil {
		return result, err
	}
	if err := config.Upgrade(state); err != nil {
		return result, err
	}
	if err := bootstrap.Install(ctx, state); err != nil {
		return result, err
	}
	next := receipt{Digest: digest}
	for _, profile := range profiles {
		next.Profiles = append(next.Profiles, profile.registration)
	}
	// Record ownership first so interrupted installation remains removable.
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if err := saveReceipt(options.Home, next); err != nil {
		return result, err
	}
	if err := copyBinary(root, options.Executable, digest); err != nil {
		return result, err
	}
	for _, profile := range profiles {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := writeProfile(root, profile, false); err != nil {
			return result, err
		}
	}
	if options.MigrateState != nil {
		if err := options.MigrateState(ctx, state.Name()); err != nil {
			return result, err
		}
	}
	tscompiler.Prune(state)
	workerd.Prune(state)
	searchbin.Prune(state)
	rtk.Prune(state)
	result = Installed{Binary: binary, PathMissing: pathMissing, ManualPath: manualPath}
	if options.PrepareExtension != nil {
		return result, options.PrepareExtension(ctx, state.Name())
	}
	return result, nil
}
