// Purpose: Convert completed command output into sanitized excerpts and typed outcomes.
// Pattern: Command result projection.
// Usage: The executor-owned command archive formats each terminal result once.
// Related: internal/tools/local/command_archive.go, internal/tools/local/output.go.
package local

import (
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"

	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/tools/local/process"
	resultfmt "github.com/keonho-kim/meca/internal/tools/result"
)

func (e *Executor) encodeCommand(id string, output process.Output, runErr error, capture *liveCommandCapture) (toolapi.Result, error) {
	output.CommandID = id
	var archiveErr, projectionErr error
	texts := [2]string{output.Stdout, output.Stderr}
	for i, stream := range []string{"stdout", "stderr"} {
		previous := capture.streams[i]
		// Share unused space with the longer stream. Capture integrity and
		// final diagnostics still take precedence when the model has no room.
		limit := max(outputExcerptBytes, output.ViewBytes-min(output.ViewBytes/2, len(texts[1-i])))
		widen := limit > outputExcerptBytes && previous.bytes > len(previous.excerpt)
		revision := output.Revisions[i]
		if revision == 0 {
			revision = previous.revision + 1
		}
		if widen || previous.incremental || revision != previous.revision || e.commandVersion() < 0 || previous.version != e.commandVersion() {
			previous.revision = 0
			previous, archiveErr = e.projectCapture(id, stream, previous, process.Capture{Revision: revision, Text: texts[i]}, limit)
			projectionErr = errors.Join(projectionErr, archiveErr)
		}
		capture.streams[i] = previous
	}
	output.Stdout, output.StdoutPath = capture.streams[0].excerpt, capture.streams[0].path
	output.Stderr, output.StderrPath = capture.streams[1].excerpt, capture.streams[1].path
	output.StdoutCapturedBytes, output.StderrCapturedBytes = capture.streams[0].bytes, capture.streams[1].bytes
	runErr = errors.Join(runErr, projectionErr)
	result, err := resultfmt.Encode(output, fmt.Sprintf("Process %s; exit code %d", output.Status, output.ExitCode))
	if err != nil {
		return result, errors.Join(runErr, err)
	}
	result.Started = output.Started
	result.Process = &toolapi.ProcessOutcome{Status: output.Status, ExitCode: output.ExitCode, Truncated: output.Truncated}
	result.Failed = runErr != nil || output.Status != "exited" || output.ExitCode < 0
	if result.Failed || output.ExitCode != 0 {
		result.Process.Diagnostic = commandDiagnostic(output.Stdout, output.Stderr)
	}
	if runErr != nil {
		result.Failure = faults.FailureOf(runErr)
	} else if result.Failed {
		result.Failure = &faults.Failure{Code: diagcatalog.ProcessFailed, Detail: result.Summary, Next: diagcatalog.Text(diagcatalog.LocalInterpretStdoutStderrAndTheExitCode)}
	}
	return result, projectionErr
}

func commandDiagnostic(stdout, stderr string) string {
	text := strings.TrimSpace(stderr)
	if text == "" {
		text = strings.TrimSpace(stdout)
	}
	if len(text) <= 16*1024*1024 {
		return text
	}
	start := len(text) - 16*1024*1024
	for !utf8.RuneStart(text[start]) {
		start++
	}
	return "[diagnostic tail; see original captured output]\n" + text[start:]
}
