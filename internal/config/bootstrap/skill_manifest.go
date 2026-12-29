// Purpose: Track release-owned skill paths and preserve collisions before a refresh.
// Pattern: Installation-scoped file reconciliation under the skill directory lease.
// Usage: bootstrapSkills prepares a refresh and commits its manifest after publication.
// Related: internal/config/bootstrap/skills.go, internal/config/statefs/files.go.
package bootstrap

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

const manifestName = "skills-manifest.json"

type skillManifest struct {
	Version int               `json:"version"`
	Bundle  string            `json:"bundle"`
	Files   map[string]string `json:"files"`
}

type skillRefresh struct {
	root              *os.Root
	previous, current skillManifest
	encoded           []byte
	backup            string
	buffer            []byte
}

// The content digest identifies a release even for local, untagged builds.
var releaseManifest = sync.OnceValues(func() (skillManifest, error) {
	m := skillManifest{Version: 1, Files: make(map[string]string)}
	buffer := make([]byte, 32<<10)
	err := fs.WalkDir(defaultSkillFiles, "defaults", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := defaultSkillFiles.Open(name)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.CopyBuffer(h, f, buffer)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		key := strings.TrimPrefix(name, "defaults/")
		sum := h.Sum(nil)
		m.Files[key] = hex.EncodeToString(sum)
		return nil
	})
	m.Bundle = m.digest()
	return m, err
})

func (m skillManifest) digest() string {
	hash := sha256.New()
	for _, key := range slices.Sorted(maps.Keys(m.Files)) {
		io.WriteString(hash, key)
		io.WriteString(hash, "\x00")
		io.WriteString(hash, m.Files[key])
		io.WriteString(hash, "\n")
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func prepareRefresh(state *os.Root) (*skillRefresh, error) {
	current, err := releaseManifest()
	if err != nil {
		return nil, err
	}
	plan := &skillRefresh{root: state, current: current, buffer: make([]byte, 32<<10)}
	plan.encoded, err = json.Marshal(current)
	if err != nil {
		return nil, err
	}
	info, err := state.Lstat(manifestName)
	if errors.Is(err, fs.ErrNotExist) {
		return plan, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return nil, fault.Errorf(diag.BootstrapInvalidSkillManifest)
	}
	f, err := state.Open(manifestName)
	if err != nil {
		return nil, err
	}
	data := make([]byte, info.Size())
	_, readErr := io.ReadFull(f, data)
	now, statErr := f.Stat()
	if err = errors.Join(readErr, statErr, f.Close()); err != nil {
		return nil, err
	}
	if !filemeta.SameSnapshot(info, now) {
		return nil, fault.Errorf(diag.BootstrapChangedDuringInitialization, manifestName)
	}
	if bytes.Equal(data, plan.encoded) && info.Mode().Perm() == 0600 {
		plan.previous = current
		plan.encoded = nil
		return plan, nil
	}
	if json.Unmarshal(data, &plan.previous) != nil || plan.previous.Version != 1 || plan.previous.Files == nil || plan.previous.Bundle != plan.previous.digest() {
		return nil, fault.Errorf(diag.BootstrapInvalidSkillManifest)
	}
	return plan, nil
}

func (p *skillRefresh) commit() error {
	if p.encoded == nil {
		return nil
	}
	return statefs.Replace(p.root, manifestName, p.encoded)
}

func (p *skillRefresh) refresh(root *os.Root, name, relative string, read func(string) ([]byte, error)) error {
	info, err := root.Lstat(name)
	if err == nil {
		if !info.Mode().IsRegular() {
			return fault.New(diag.FailedPrecondition, diag.BootstrapSkillFileMustBeRegular, relative)
		}
		hash, err := p.digest(root, name, info)
		if err != nil {
			return err
		}
		if hash == p.current.Files[relative] {
			const permissions = os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky
			if info.Mode()&permissions == 0600 {
				return nil
			}
		} else if hash != p.previous.Files[relative] {
			// A new release path can collide with a personal file. Never lose its bytes.
			if err := p.preserve(relative, info); err != nil {
				return err
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	content, err := read(name)
	if err != nil {
		return err
	}
	if info == nil {
		return statefs.PublishMissing(root, name, content)
	}
	now, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !filemeta.SameSnapshot(info, now) {
		return fault.Errorf(diag.BootstrapChangedDuringInitialization, relative)
	}
	return statefs.Replace(root, name, content)
}

func (p *skillRefresh) digest(root *os.Root, name string, info fs.FileInfo) (string, error) {
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, readErr := io.CopyBuffer(h, io.LimitReader(f, info.Size()+1), p.buffer)
	now, statErr := f.Stat()
	if err = errors.Join(readErr, statErr, f.Close()); err != nil {
		return "", err
	}
	if n != info.Size() || !filemeta.SameSnapshot(info, now) {
		return "", fault.Errorf(diag.BootstrapChangedDuringInitialization, name)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (p *skillRefresh) preserve(relative string, info fs.FileInfo) error {
	if p.backup == "" {
		p.backup = "skill-backup-" + rand.Text()
		if err := p.root.Mkdir(p.backup, 0700); err != nil {
			return err
		}
	}
	target := path.Join(p.backup, relative)
	if err := p.root.MkdirAll(path.Dir(target), 0700); err != nil {
		return err
	}
	if err := p.root.Link(path.Join("skills", relative), target); err != nil {
		return err
	}
	saved, err := p.root.Lstat(target)
	if err != nil {
		return err
	}
	if !filemeta.SameSnapshot(saved, info) {
		return fault.Errorf(diag.BootstrapChangedDuringInitialization, relative)
	}
	directory, err := p.root.OpenRoot(path.Dir(target))
	if err != nil {
		return err
	}
	return errors.Join(statefs.SyncDirectory(directory), directory.Close(), statefs.SyncDirectory(p.root))
}
