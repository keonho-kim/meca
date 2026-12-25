// Purpose: Refresh unmodified profiles and preserve local instructions across upgrades.
// Pattern: Filesystem synchronization boundary.
// Usage: Install invokes Refresh under its exclusive application-state lease.
// Related: internal/config/prompts/prompts.go, internal/commands/install/install.go, internal/config/statefs/files.go.
package prompts

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"

	"io"
	"os"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/config/statefs"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func Refresh(root *os.Root) (err error) {
	if err := prepareDirectory(root); err != nil {
		return err
	}
	for _, profile := range prompt.Profiles() {
		if err := refreshProfile(root, profile); err != nil {
			return err
		}
	}
	return nil
}

func refreshProfile(root *os.Root, profile prompt.Profile) (err error) {
	if err := prepareProfile(root, profile); err != nil {
		return err
	}
	directory, err := root.OpenRoot("prompts/" + string(profile))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, directory.Close()) }()
	defaults := prompt.DefaultsFor(profile)
	for name, text := range defaults.Files() {
		body := []byte(*text)
		if err := refreshFile(directory, name, body); err != nil {
			return err
		}
	}
	return nil
}

// Pre-manifest release fingerprints let the first upgrade distinguish shipped
// templates from local edits. Subsequent upgrades use per-file fingerprints.
var previousDefaults = map[string]bool{
	"253ccff968e6a1d3299984d1b94a7fe5174f69b420459756bdb2a20f128087c9": true,
	"59a0f24c8cd7e094a9670df1b8e17e8691e12fd61520ab32df7cd836216de4c7": true,
	"5b9b6d4f56a167034228a4114b940bb11d2f044e9995e3a3b4542a26c7ef22e1": true,
	"89f535736d1acb849d09dfed08a0a0a995f4e00fb7539aa775ad1746a0c7038b": true,
}

func refreshFile(dir *os.Root, name string, body []byte) error {
	marker := "." + name + ".sha256"
	current, err := readBounded(dir, name, prompt.MaxTemplateBytes)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil && !bytes.Equal(current, body) {
		digest := fmt.Sprintf("%x", sha256.Sum256(current))
		last, readErr := readBounded(dir, marker, 64)
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			return readErr
		}
		if string(last) != digest && !(errors.Is(readErr, os.ErrNotExist) && previousDefaults[digest]) {
			return nil
		}
	}
	if !bytes.Equal(current, body) {
		if err := statefs.Write(dir.Name(), name, body); err != nil {
			return err
		}
	}
	next := fmt.Sprintf("%x", sha256.Sum256(body))
	prior, err := readBounded(dir, marker, 64)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if string(prior) == next {
		return nil
	}
	return statefs.Write(dir.Name(), marker, []byte(next))
}

func readBounded(dir *os.Root, name string, limit int64) ([]byte, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, faults.Errorf(diagcatalog.PromptsMustBeARegularBoundedPromptFile, name)
	}
	file, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, limit+1))
}
