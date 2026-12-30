// Purpose: Apply prepared recursive directory creation and preserve partial execution facts.
// Pattern: Filesystem mutation adapter.
// Usage: Prepared directory operations invoke createDirectories after scope and current-target checks.
// Related: internal/tools/local/directories.go, internal/tools/local/operation.go.
package local

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	resultfmt "github.com/keonho-kim/meca/internal/tools/result"
)

type directoryOperation struct {
	operation
	directories []directoryTarget
}

func (op *directoryOperation) execute(ctx context.Context) (toolapi.Result, error) {
	if err := op.mutable(); err != nil {
		return toolapi.Result{}, err
	}
	current, err := op.executor.directoryTargets(op.scope, op.input.Path)
	if err != nil {
		return toolapi.Result{}, err
	}
	if len(current) != len(op.directories) {
		return toolapi.Result{}, directoryStale()
	}
	for i, dir := range current {
		old := op.directories[i]
		if dir.target.absolute != old.target.absolute || (dir.info == nil) != (old.info == nil) ||
			dir.info != nil && !os.SameFile(dir.info, old.info) {
			return toolapi.Result{}, directoryStale()
		}
	}
	var created []string
	var changes []toolapi.FileChange
	requested := current[len(current)-1].target.absolute
	var parentIdentity os.FileInfo
	finish := func(cause error) (toolapi.Result, error) {
		result, encodeErr := resultfmt.Encode(struct {
			Action  string   `json:"action"`
			Changed bool     `json:"changed"`
			Created []string `json:"created"`
			Path    string   `json:"path"`
		}{"create_directory", len(created) > 0, created, requested}, fmt.Sprintf("Created directories: %d", len(created)))
		result.Changes = changes
		result.Failed = cause != nil
		if cause == nil {
			result.Versions = map[string]string{requested: "directory"}
		}
		return result, errors.Join(cause, encodeErr)
	}
	for _, dir := range current {
		if err := ctx.Err(); err != nil {
			return finish(err)
		}
		if dir.info != nil {
			parentIdentity = dir.info
			continue
		}
		// Open the parent itself so a concurrent path substitution cannot redirect
		// Mkdir through a newly introduced symlink.
		parentPath := filepath.Dir(dir.target.absolute)
		parentTarget, err := op.executor.resolve(op.scope, parentPath)
		if err != nil {
			return finish(err)
		}
		if parentTarget.absolute != parentPath {
			return finish(faults.Errorf(diagcatalog.LocalDirectoryParentChanged, parentPath))
		}
		parent, err := parentTarget.root.OpenRoot(parentTarget.relative)
		if err != nil {
			return finish(err)
		}
		info, statErr := parent.Stat(".")
		if statErr != nil || parentIdentity == nil || !os.SameFile(info, parentIdentity) {
			return finish(errors.Join(faults.Errorf(diagcatalog.LocalDirectoryParentIdentityChanged, parentPath), statErr, parent.Close()))
		}
		name := filepath.Base(dir.target.absolute)
		err = parent.Mkdir(name, 0755)
		if err == nil {
			created = append(created, dir.target.absolute)
			changes = append(changes, toolapi.FileChange{Action: "create_directory", Path: dir.target.absolute, BeforeDigest: "missing", AfterDigest: "directory"})
			parentIdentity, err = parent.Stat(name)
		}
		closeErr := parent.Close()
		if err != nil || closeErr != nil {
			return finish(errors.Join(err, closeErr))
		}
	}
	return finish(nil)
}
func directoryStale() error {
	return &faults.Failure{Code: diagcatalog.StaleTarget, Detail: diagcatalog.Text(diagcatalog.LocalDirectoryTargetsChangedAfterPreparation), Next: diagcatalog.Text(diagcatalog.LocalInspectTheCurrentDirectoryPathsAndRetry)}
}
