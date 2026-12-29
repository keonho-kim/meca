// Purpose: Publish and verify the native tools shipped in the current MECA binary.
// Pattern: Content-addressed installation under the private state directory.
// Usage: Compiler and search adapters resolve a verified executable on demand.
// Related: devtools/cmd/tsbundle/main.go, internal/config/statefs/root.go.
package nativeruntime

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Binary struct {
	Name, File, Digest string
	Compressed         []byte
	Notices            map[string][]byte
	mu                 sync.Mutex
	verified           identity
}

func (b *Binary) Resolve(ctx context.Context, home string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	dir := filepath.Join(home, statefs.DirectoryName, "runtime")
	name := b.Name + "-" + b.Digest
	path := filepath.Join(dir, name, b.File+Suffix)
	if b.verified.path == path {
		if current, err := identify(path); err == nil && current == b.verified {
			return path, nil
		}
	}
	if !filepath.IsAbs(home) {
		return "", fault.New(diag.RuntimeIntegrityFailed, diag.RuntimeIntegrity)
	}
	state, err := statefs.Open(filepath.Dir(dir))
	if err != nil {
		return "", err
	}
	defer state.Close()
	root, err := statefs.Open(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	lock, err := statefs.Lock(ctx, root)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		if err = b.install(ctx, root, name); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	} else if !trustedDirectory(filepath.Join(dir, name), info) {
		return "", fault.New(diag.RuntimeIntegrityFailed, diag.RuntimeIntegrity)
	}
	current, err := identify(path)
	if err != nil {
		return "", err
	}
	file, err := root.Open(name + "/" + b.File + Suffix)
	if err != nil {
		return "", err
	}
	defer file.Close()
	h := sha256.New()
	if _, err = io.Copy(h, file); err != nil {
		return "", err
	}
	after, err := identify(path)
	if err != nil || current != after || hex.EncodeToString(h.Sum(nil)) != b.Digest {
		return "", fault.New(diag.RuntimeIntegrityFailed, diag.RuntimeIntegrity)
	}
	b.verified = current
	return path, nil
}

func (b *Binary) install(ctx context.Context, root *os.Root, name string) error {
	temp := ".install-" + rand.Text()
	if err := root.Mkdir(temp, 0700); err != nil {
		return err
	}
	defer root.RemoveAll(temp)
	for file, data := range b.Notices {
		if err := root.WriteFile(temp+"/"+file, data, 0600); err != nil {
			return err
		}
	}
	reader, err := gzip.NewReader(bytes.NewReader(b.Compressed))
	if err != nil {
		return err
	}
	defer reader.Close()
	out, err := root.OpenFile(temp+"/"+b.File+Suffix, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, reader)
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return root.Rename(temp, name)
}
