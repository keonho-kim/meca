//go:build !windows

// Purpose: Add or remove only MECA-owned PATH blocks in shell configuration.
// Pattern: Shell configuration adapter.
// Usage: Install plans registrations; Uninstall removes exact recorded blocks.
// Related: internal/commands/install/state.go, internal/commands/install/install.go.
package install

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/atomicfile"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const pathBlock = "# >>> meca PATH >>>\ncase \":$PATH:\" in\n  *\":$HOME/.local/bin:\"*) ;;\n  *) export PATH=\"$HOME/.local/bin:$PATH\" ;;\nesac\n# <<< meca PATH <<<\n"

type profileChange struct {
	registration
	body    []byte
	mode    os.FileMode
	before  []byte
	existed bool
}

func validProfile(name string) bool {
	switch name {
	case ".zshrc", ".bashrc", ".bash_profile", ".bash_login", ".profile":
		return true
	}
	return false
}

func profileNames(root *os.Root, shell string) ([]string, error) {
	switch filepath.Base(shell) {
	case "zsh":
		return []string{".zshrc"}, nil
	case "bash":
		for _, name := range []string{".bash_profile", ".bash_login"} {
			if _, err := root.Lstat(name); err == nil {
				return []string{".bashrc", name}, nil
			} else if !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		}
		return []string{".bashrc", ".profile"}, nil
	case "sh", "dash":
		return []string{".profile"}, nil
	default:
		return nil, faults.Errorf(diagcatalog.InstallAutomaticPATHRegistrationSupportsZshBashAnd, shell)
	}
}

func planProfiles(root *os.Root, names []string, previous []registration, remove bool) ([]profileChange, error) {
	records := map[string]registration{}
	for _, r := range previous {
		records[r.Name] = r
	}
	var changes []profileChange
	for _, name := range names {
		body, exists, mode, err := readFile(root, name)
		if err != nil {
			return nil, err
		}
		r, known := records[name]
		if !known {
			r = registration{Name: name, Created: !exists, Separator: len(body) > 0 && body[len(body)-1] != '\n'}
		}
		text := string(body)
		count := strings.Count(text, pathBlock)
		if count > 1 || strings.Contains(text, "# >>> meca PATH >>>") && count == 0 {
			return nil, faults.Errorf(diagcatalog.InstallContainsAnEditedMECAPATHBlockRestore, name)
		}
		block := pathBlock
		if r.Separator {
			block = "\n" + block
		}
		if remove {
			if !exists || count == 0 {
				continue
			}
			if !strings.Contains(text, block) {
				return nil, faults.Errorf(diagcatalog.InstallRegistrationBoundaryChanged, name)
			}
			text = strings.Replace(text, block, "", 1)
		} else if count == 0 {
			text += block
		}
		changes = append(changes, profileChange{r, []byte(text), mode, body, exists})
	}
	return changes, nil
}

func writeProfile(root *os.Root, change profileChange, remove bool) (err error) {
	current, exists, mode, err := readFile(root, change.Name)
	if err != nil {
		return err
	}
	if exists != change.existed || mode != change.mode || !bytes.Equal(current, change.before) {
		return faults.Errorf(diagcatalog.InstallChangedDuringInstallationRetryWithTheCurrent, change.Name)
	}
	if remove && change.Created && len(change.body) == 0 {
		return root.Remove(change.Name)
	}
	return atomicfile.Publish(root, ".meca-profile-", change.mode, atomicfile.Bytes(change.body), func(tmp string) error {
		return root.Rename(tmp, change.Name)
	})
}
