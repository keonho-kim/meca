// Purpose: Allocate Swarm child directories before any child starts.
// Pattern: Batch planning followed by a guarded filesystem effect.
// Usage: delegate validates all claims, then prepares the directories on execution.
// Related: internal/commands/teamrequest/delegation.go, internal/tools/local/filesystem/paths.go.
package teamrequest

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/team/contribution"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/workspacegate"
)

func (b *batch) planDirectories(values tool.Values, tasks []tool.Values) error {
	root, _ := values["root"].(string)
	for i, v := range tasks {
		t := &b.Tasks[i]
		scope, _ := v["scope"].(string)
		t.shared = scope == ""
		if scope == "" && root == "" {
			for j := range b.owner.jobs {
				old := &b.owner.jobs[j]
				if t.Session != "" && old.session == t.Session || t.Session == "" && old.session == "" && old.key == t.key {
					t.Directory = old.directory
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
			t.Directory = filepath.Join(b.workspace.Project(), root, scope)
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
func (c *coordinator) directoryBusy(path string) bool {
	if path == "" {
		return false
	}
	for i := range c.jobs {
		j := &c.jobs[i]
		if j.status == "running" && j.directory != "" && contribution.Overlaps(j.directory, path) {
			return true
		}
	}
	return false
}

// The parent owns common files. Never infer a command's write set from shell text.
func (c *coordinator) CheckParent(call tool.Call, prepared tool.Preparation) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == 0 {
		return nil
	}
	switch call.Name {
	case "delegate", "wait", "stop", "read_file", "list_directory", "view_image", "web_fetch":
		return nil
	case "write_file", "edit_file", "create_directory":
		if len(prepared.Paths) == 0 {
			break
		}
		for i := range c.jobs {
			child := &c.jobs[i]
			if !child.active() {
				continue
			}
			for _, path := range prepared.Paths {
				if child.directory == "" || contribution.Overlaps(path, child.directory) {
					return fault.New(diag.FailedPrecondition, diag.SwarmPathOwned, i+1)
				}
			}
		}
		return nil
	}
	return fault.New(diag.FailedPrecondition, diag.SwarmAwaitChildren)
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
	canonical, err := b.workspace.ReadTarget(path)
	if err != nil {
		return err
	}
	if path != canonical || b.owner.base.Vault.Redact(path) != path {
		return fault.New(diag.InvalidArgument, diag.SwarmInvalidDirectory)
	}
	return nil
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
