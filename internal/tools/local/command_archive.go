// Purpose: Store sanitized command results within the executor's acknowledged-artifact retention budget.
// Pattern: Executor-owned ephemeral result archive.
// Usage: A command waiter archives once; tools and runtime read results until retention expiry or cleanup.
// Related: internal/tools/local/artifact_retention.go, internal/tools/local/commands.go.
package local

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/atomicfile"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/tools/local/process"
)

func (e *Executor) commandPath(id, suffix string) (string, error) {
	if !strings.HasPrefix(id, "cmd_") || len(id) > 128 || len(id) <= 4 || strings.ContainsFunc(id[4:], func(r rune) bool { return r > 127 || !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		return "", faults.Errorf(diagcatalog.LocalInvalidCommandIdUseAnIDReturned)
	}
	return filepath.Join(e.artifacts, id+suffix), nil
}

func (e *Executor) archiveCommand(id, command string, output process.Output, runErr error) error {
	capture := e.liveOutputs.command(id)
	capture.mu.Lock()
	defer capture.mu.Unlock()
	result, err := e.encodeCommand(id, output, runErr, capture)
	if err != nil {
		return err
	}
	result.Process.CommandID = id
	result.Process.Command = e.redact(command)
	path, pathErr := e.commandPath(id, ".json")
	if pathErr != nil {
		return pathErr
	}
	body, marshalErr := json.Marshal(result)
	if marshalErr != nil {
		return marshalErr
	}
	// Only the owning waiter writes; done is closed after this file is complete.
	if err := e.replaceArtifact(id, path, len(body), atomicfile.Bytes(body)); err != nil {
		return err
	}
	capture.finalized = true
	return nil
}

func (e *Executor) readCommandResult(id string) (toolapi.Result, error) {
	var result toolapi.Result
	path, err := e.commandPath(id, ".json")
	if err != nil {
		return result, err
	}
	body, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return result, faults.Errorf(diagcatalog.LocalUnknownCommandIdInThisSession, id)
	}
	if err != nil {
		return result, err
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return result, err
	}
	return result, err
}

func (e *Executor) AcknowledgeCommand(id string) error {
	if _, err := e.commandPath(id, ".json"); err != nil {
		return err
	}
	if done, err := e.commands.Done(id); err == nil {
		select {
		case <-done:
		default:
			return faults.Errorf(diagcatalog.LocalCommandIsStillRunningWaitForCompletion)
		}
	}
	e.commands.Acknowledge(id)
	e.liveOutputs.forget(id)
	e.retained.acknowledge(id)
	return nil
}
