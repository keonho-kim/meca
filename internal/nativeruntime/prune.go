// Purpose: Retire obsolete content-addressed executables after successful installation.
// Pattern: Conservative ownership verification under the exclusive MECA state lease.
// Usage: The installer calls Prune after migrations while no previous workers are active.
// Related: internal/nativeruntime/install.go, internal/commands/install/install.go.
package nativeruntime

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"strings"
)

// Prune is best effort. Preserve any unknown directory, changed file or user addition.
func (b *Binary) Prune(state *os.Root) {
	info, err := state.Lstat("runtime")
	if err != nil || !info.IsDir() {
		return
	}
	root, err := state.OpenRoot("runtime")
	if err != nil {
		return
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return
	}
	for _, entry := range entries {
		digest, ok := strings.CutPrefix(entry.Name(), b.Name+"-")
		if !ok || !entry.IsDir() || len(digest) != 64 || digest == b.Digest {
			continue
		}
		if b.owned(root, entry.Name(), digest) {
			_ = root.Remove(entry.Name() + "/" + b.File + Suffix)
			for file := range b.Notices {
				_ = root.Remove(entry.Name() + "/" + file)
			}
			_ = root.Remove(entry.Name())
		}
	}
}

func (b *Binary) owned(root *os.Root, name, digest string) bool {
	dir, err := root.OpenRoot(name)
	if err != nil {
		return false
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || entry.Name() != b.File+Suffix && b.Notices[entry.Name()] == nil {
			return false
		}
	}
	f, err := dir.Open(b.File + Suffix)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && hex.EncodeToString(h.Sum(nil)) == digest
}
