// Purpose: Stage complete files relative to an owned directory and remove failed drafts.
// Pattern: Synchronous publication boundary.
// Usage: Callers choose the final link or rename, its validation and directory sync policy.
// Related: internal/config/statefs/files.go, internal/fileview/editor_write.go, internal/tools/local/file/write.go.
package atomicfile

import (
	"crypto/rand"
	"errors"
	"os"

	"github.com/keonho-kim/meca/internal/filemeta"
)

// Publish calls commit only after the sibling file is synced and closed.
// Neither callback owns the temporary file. The caller supplies a trusted prefix.
func Publish(root *os.Root, prefix string, mode os.FileMode, write func(*os.File) error, commit func(string) error) (err error) {
	name := prefix + rand.Text()
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() {
		if cleanup := root.Remove(name); cleanup != nil && !errors.Is(cleanup, os.ErrNotExist) {
			err = errors.Join(err, cleanup)
		}
	}()
	if err = write(file); err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return commit(name)
}

// Bytes lends content to a synchronous publication without an intermediate copy.
func Bytes(content []byte) func(*os.File) error {
	return func(file *os.File) error { _, err := file.Write(content); return err }
}

// SyncDirectory makes a committed name durable. Batched publishers may call it once.
func SyncDirectory(root *os.Root, path string) error {
	dir, err := root.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(filemeta.SyncDir(dir), dir.Close())
}
