// Purpose: Project committed execution facts into compact public observations without I/O.
// Pattern: Pure operation-to-message transformation.
// Usage: Peer.observe applies deduplication and commits the returned observation.
// Related: internal/agent/team/observations.go, internal/agent/channel/message.go.
package team

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/channel"
	runrecord "github.com/keonho-kim/meca/internal/agent/record"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

func operationObservation(member, projectRoot string, event runrecord.Event) channel.Message {
	op := event.Operation
	var text strings.Builder
	if a := codemode.NativeAction(op.Name); a.Group != "" {
		text.WriteString("tool=" + a.Group)
		if a.Verb != "" {
			text.WriteString(" action=" + a.Verb)
		}
	} else {
		text.WriteString(op.Name)
	}
	// Report the actual process exit below. Starting the command can succeed even if it fails.
	if op.Process == nil || op.Status != "tool_succeeded" {
		text.WriteString(" " + op.Status)
	}
	var paths []string
	for _, change := range op.Changes {
		for _, path := range []string{change.Path, change.Destination} {
			if path == "" {
				continue
			}
			if !filepath.IsAbs(path) {
				path = filepath.Join(projectRoot, path)
			}
			paths = append(paths, filepath.Clean(path))
		}
		text.WriteString("\n" + change.Action + " " + change.Path)
		if change.Destination != "" {
			text.WriteString(" -> " + change.Destination)
		}
	}
	for _, path := range op.AffectedPaths {
		if !filepath.IsAbs(path) {
			path = filepath.Join(projectRoot, path)
		}
		paths = append(paths, filepath.Clean(path))
		text.WriteString("\nMay have affected: " + path)
	}
	if process := op.Process; process != nil {
		text.WriteString("\nCommand " + process.Status)
		if !toolapi.CommandActive(process.Status) {
			fmt.Fprintf(&text, "; exit=%d", process.ExitCode)
		}
		if len(op.Command) <= 4096 {
			text.WriteString("\n" + op.Command)
		}
	}
	if op.Failure != nil {
		text.WriteString("\nFailure: " + op.Failure.Code + "; ask " + member + " for details if relevant.")
		if detail, _, _ := strings.Cut(op.Failure.Detail, "\n"); len(detail) <= 4096 {
			text.WriteString("\n" + detail)
		}
	}
	if event.Reference != nil && event.Reference.Shared != "" {
		text.WriteString("\nResult: const {status, value} = await tools.history({action:'read',ref:'" + event.Reference.Shared + "'})")
	}
	passive := (len(paths) == 0 || op.Name == "create_directory") && op.Failure == nil && op.Status == "tool_succeeded"
	if process := op.Process; process != nil && !toolapi.CommandActive(process.Status) && (process.Status != "exited" || process.ExitCode != 0) {
		passive = false
	}
	return channel.Message{From: member, Text: text.String(), Observation: true, Passive: passive, ChangedPaths: paths, Reference: event.Reference}
}
