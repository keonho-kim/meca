// Purpose: Share compact directory names for a burst of project mentions.
// Pattern: Reader-local immutable snapshots with one cancellable traversal at a time.
// Usage: Suggestions borrows the index until its guarded name traversal finishes.
// Related: internal/fileview/mentions.go, internal/fileview/directory_snapshot.go.
package fileview

import (
	"context"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sync/semaphore"
)

// Names are separated by NUL. A trailing slash denotes a directory.
// The cache never owns a file handle, file contents or permission decisions.
type namePage struct {
	info  fs.FileInfo
	names string
	cost  int
}

type mentionIndex struct {
	gate  *semaphore.Weighted
	idle  *time.Timer
	pages map[string]namePage
	bytes int
}

func newMentionIndex() *mentionIndex {
	return &mentionIndex{gate: semaphore.NewWeighted(1)}
}

// No watcher or worker stays alive between searches. An older callback must
// never discard a newer traversal's pages, even if it raced with Stop.
func (m *mentionIndex) release() {
	defer m.gate.Release(1)
	if m.idle != nil {
		m.idle.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(30*time.Second, func() {
		if !m.gate.TryAcquire(1) {
			return
		}
		defer m.gate.Release(1)
		if m.idle == timer {
			m.idle, m.pages, m.bytes = nil, nil, 0
		}
	})
	m.idle = timer
}

func unchanged(a, b fs.FileInfo) bool {
	return os.SameFile(a, b) && a.ModTime() == b.ModTime() && a.Mode() == b.Mode() && directoryIdentity(a) == directoryIdentity(b)
}

const nameBudget = 2 << 20

func (m *mentionIndex) directory(ctx context.Context, root *os.Root, dir string, visit func(string, bool) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := root.Lstat(dir)
	if err != nil || !info.IsDir() {
		return err
	}
	old, ok := m.pages[dir]
	if ok && unchanged(info, old.info) {
		for item := range strings.SplitSeq(old.names, "\x00") {
			if item == "" {
				continue
			}
			name, folder := strings.CutSuffix(item, "/")
			if err := visit(name, folder); err != nil {
				return err
			}
		}
		return nil
	}
	if ok {
		delete(m.pages, dir)
		m.bytes -= old.cost
	}
	file, err := root.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	var names strings.Builder
	overhead := 512 + len(dir) // Include metadata, key and map overhead in the budget.
	retain := m.bytes+overhead <= nameBudget
	for {
		batch, readErr := file.ReadDir(256)
		for _, d := range batch {
			if d.Type()&fs.ModeSymlink != 0 {
				continue
			}
			name := d.Name()
			if !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				continue
			}
			if retain && m.bytes+overhead+names.Len()+len(name)+2 <= nameBudget {
				names.WriteString(name)
				if d.IsDir() {
					names.WriteByte('/')
				}
				names.WriteByte(0)
			} else {
				retain = false
			}
			if err := visit(name, d.IsDir()); err != nil {
				return err
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	cost := overhead + names.Cap()
	if retain && m.bytes+cost <= nameBudget {
		if after, err := file.Stat(); err != nil || !unchanged(info, after) {
			return err
		}
		if m.pages == nil {
			m.pages = make(map[string]namePage)
		}
		m.pages[strings.Clone(dir)] = namePage{info, names.String(), cost}
		m.bytes += cost
	}
	return nil
}
