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
	current, err := verifyFile(path, b.Digest, root, name+"/"+b.File+Suffix)
	if err != nil {
		return "", err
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

// Verification retains only the file identity of one pinned executable.
type Verification struct {
	mu       sync.Mutex
	verified identity
	digest   string
}

func (v *Verification) Check(path, digest string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.verified.path == path && v.digest == digest {
		if id, err := identify(path); err == nil && id == v.verified {
			return nil
		}
	}
	current, err := verifyFile(path, digest, nil, "")
	if err == nil {
		v.verified = current
		v.digest = digest
	}
	return err
}

func verifyFile(path, digest string, root *os.Root, relative string) (identity, error) {
	current, err := identify(path)
	if err != nil {
		return identity{}, err
	}
	var file *os.File
	if root != nil {
		file, err = root.Open(relative)
	} else {
		file, err = os.Open(path)
	}
	if err != nil {
		return identity{}, err
	}
	defer file.Close()
	h := sha256.New()
	if _, err = io.Copy(h, file); err != nil {
		return identity{}, err
	}
	after, err := identify(path)
	if err != nil || current != after || hex.EncodeToString(h.Sum(nil)) != digest {
		return identity{}, fault.New(diag.RuntimeIntegrityFailed, diag.RuntimeIntegrity)
	}
	return current, nil
}
