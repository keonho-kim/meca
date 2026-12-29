// Purpose: Publish complete private files atomically, either replacing or preserving an existing file.
// Pattern: Simple Module (filesystem boundary).
// Usage: Used by TOML persistence and first-run bootstrap.
// Related: internal/config/statefs/root.go, internal/config/config.go, internal/config/prompts/prompts.go.

package statefs

import (
	"errors"
	"os"

	"github.com/keonho-kim/meca/internal/atomicfile"
	"github.com/keonho-kim/meca/internal/filemeta"
)

func Write(directory, name string, content []byte) (err error) {
	root, err := Open(directory)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	return Replace(root, name, content)
}

// Replace publishes one complete private file relative to an already-owned root.
func Replace(root *os.Root, name string, content []byte) (err error) {
	return atomicfile.Publish(root, ".pending-", 0600, func(f *os.File) error {
		if err := filemeta.Protect(f.Name(), false); err != nil {
			return err
		}
		_, err := f.Write(content)
		return err
	}, func(tmp string) error {
		if err := root.Rename(tmp, name); err != nil {
			return err
		}
		return SyncDirectory(root)
	})
}

// PublishMissing exposes only complete content and never replaces an existing file.
func PublishMissing(root *os.Root, name string, content []byte) error {
	added, err := publishMissing(root, name, func() ([]byte, error) { return content, nil })
	if added {
		err = errors.Join(err, SyncDirectory(root))
	}
	return err
}

// PublishMissingFiles publishes files in one directory and flushes its entries
// once. directoryChanged records child directories already created by the caller.
func PublishMissingFiles(root *os.Root, names []string, read func(string) ([]byte, error), directoryChanged bool) (err error) {
	defer func() {
		if directoryChanged {
			err = errors.Join(err, SyncDirectory(root))
		}
	}()
	for _, name := range names {
		added, err := publishMissing(root, name, func() ([]byte, error) { return read(name) })
		directoryChanged = directoryChanged || added
		if err != nil {
			return err
		}
	}
	return nil
}

func publishMissing(root *os.Root, name string, read func() ([]byte, error)) (added bool, err error) {
	if _, err := root.Lstat(name); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	content, err := read()
	if err != nil {
		return false, err
	}
	err = atomicfile.Publish(root, ".bootstrap-", 0600, atomicfile.Bytes(content), func(tmp string) error {
		err := root.Link(tmp, name)
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		added = err == nil
		return err
	})
	return added, err
}

// SyncDirectory commits changes to the entries of an already-owned directory.
func SyncDirectory(root *os.Root) error {
	return atomicfile.SyncDirectory(root, ".")
}
