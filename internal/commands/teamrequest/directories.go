// Purpose: Allocate Swarm child directories before any child starts.
// Pattern: Batch planning followed by a guarded filesystem effect.
// Usage: delegate validates all claims, then prepares the directories on execution.
// Related: internal/commands/teamrequest/delegation.go, internal/tools/local/filesystem/paths.go.
package teamrequest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/keonho-kim/meca/internal/agent/team/contribution"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/local/filesystem"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

// Normalize both directory fields against their actual parent. Only a
// lexical descendant can be rebased. checkDirectory still verifies aliases
// before preparation, creation and execution.
func bindDirectory(values tool.Values, key, base string) (string, bool) {
	path, _ := values[key].(string)
	if filepath.IsAbs(path) {
		if !filepath.IsAbs(base) || filepath.Clean(path) != strings.TrimRight(path, string(filepath.Separator)) {
			return "", false
		}
		relative, err := filepath.Rel(base, path)
		if err != nil {
			return "", false
		}
		path = relative
		values[key] = path
	}
	if path == "." {
		values[key] = ""
		return "", true
	}
	return path, relativeDirectory(path)
}

func (b *batch) planDirectories(values tool.Values, tasks []tool.Values) error {
	root, _ := values["root"].(string)
	for i, v := range tasks {
		t := &b.Tasks[i]
		directory, _ := v["directory"].(string)
		t.shared = directory == ""
		if directory == "" && root == "" {
			if b.owner.reader != nil {
				continue
			}
			for old := b.owner.byObjective[bucket(t.key)]; old != nil; old = old.same {
				if !old.started && old.key == t.key {
					t.Directory, t.shared = old.directory, old.shared
					break
				}
			}
			if t.Directory == "" {
				continue
			}
		}
		if b.workspace == nil {
			if b.owner.service.Workspace == nil {
				return fault.New(diag.FailedPrecondition, diag.SwarmProjectUnavailable)
			}
			var err error
			b.workspace, err = b.owner.service.Workspace()
			if err != nil {
				return err
			}
		}
		if t.Directory == "" {
			t.Directory = filepath.Join(b.workspace.Project(), root, directory)
		}
		if err := b.checkDirectory(t.Directory); err != nil {
			return err
		}
	}
	return nil
}

// Identical instructions in disjoint workspaces are independent.
func (t *assignment) matches(key [32]byte, directory string) bool {
	return t.key == key && (t.Directory == "" || directory == "" || contribution.Overlaps(t.Directory, directory))
}

// Overlap is temporary. Let the normal completion queue wake the next
// owner. Only explicit after dependencies propagate a predecessor failure.
func (c *coordinator) directoryBusy(t *assignment) bool {
	if t.Directory == "" {
		return false
	}
	for _, i := range c.activeIDs {
		j := c.jobs[i]
		// The common root sets the working directory, not an exclusive claim.
		// Each file effect still acquires its normal workspace lease.
		if j.shared && t.shared && j.directory == t.Directory {
			continue
		}
		if j.status == "running" && j.directory != "" && contribution.Overlaps(j.directory, t.Directory) {
			return true
		}
	}
	return false
}

func scopedTool(name string) bool {
	switch name {
	case "read_file", "list_directory", "view_image", "web_fetch", "create_directory":
		return true
	}
	return tool.FileMutation(name)
}

// The parent owns common files. Never infer a command's write set from shell text.
func (c *coordinator) CheckParent(call tool.Call, prepared tool.Preparation) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.activeIDs) == 0 {
		return nil
	}
	if !scopedTool(call.Name) {
		switch call.Name {
		case "delegate", "resume_task", "swarm_wait", "stop":
			return nil
		}
		return fault.New(diag.FailedPrecondition, diag.SwarmAwaitChildren)
	}
	if tool.FileMutation(call.Name) || call.Name == "create_directory" {
		if len(prepared.Paths) == 0 {
			return fault.New(diag.FailedPrecondition, diag.SwarmAwaitChildren)
		}
		for _, i := range c.activeIDs {
			child := c.jobs[i]
			if !child.active() {
				continue
			}
			for _, path := range prepared.Paths {
				if child.directory == "" || contribution.Overlaps(path, child.directory) {
					return fault.New(diag.FailedPrecondition, diag.SwarmPathOwned, i)
				}
			}
		}
	}
	return nil
}

func relativeDirectory(path string) bool {
	if path == "" {
		return true
	}
	if !filepath.IsLocal(path) || strings.HasPrefix(path, "~") {
		return false
	}
	for part := range strings.SplitSeq(path, string(filepath.Separator)) {
		if part == ".." || part != strings.TrimSpace(part) {
			return false
		}
	}
	return true
}

func (b *batch) checkDirectory(path string) error {
	project := b.workspace.Project()
	if !filesystem.Within(project, path) || b.owner.base.Vault.Redact(path) != path {
		return fault.New(diag.InvalidArgument, diag.SwarmInvalidDirectory)
	}
	canonical, err := b.workspace.ReadTarget(path)
	if err == nil {
		if path != canonical {
			return fault.New(diag.InvalidArgument, diag.SwarmInvalidDirectory)
		}
		var info os.FileInfo
		info, err = os.Stat(path)
		if errors.Is(err, os.ErrNotExist) || err == nil && info.IsDir() {
			return nil
		}
	}
	if err != nil && !errors.Is(err, syscall.ENOTDIR) {
		return err
	}
	relative, _ := filepath.Rel(project, path)
	return fault.New(diag.Conflict, diag.SwarmDirectoryConflict, relative)
}

func (b *batch) prepareDirectories(ctx context.Context) error {
	release, err := workspacegate.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	if err = b.workspace.Check(); err != nil {
		return err
	}
	root, err := os.OpenRoot(b.workspace.Project())
	if err != nil {
		return err
	}
	defer root.Close()
	for _, t := range b.Tasks {
		if t.Directory == "" {
			continue
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = b.checkDirectory(t.Directory); err != nil {
			return err
		}
	}
	for _, t := range b.Tasks {
		if t.Directory == "" {
			continue
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		relative, err := filepath.Rel(root.Name(), t.Directory)
		if err != nil {
			return err
		}
		if err = root.MkdirAll(relative, 0755); err != nil {
			return err
		}
		if err = b.checkDirectory(t.Directory); err != nil {
			return err
		}
	}
	return b.workspace.Check()
}
