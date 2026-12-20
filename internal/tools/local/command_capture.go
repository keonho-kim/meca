// Purpose: Reconstruct a command original from its existing logs only at the durable commit boundary.
// Pattern: Deferred projection with request-shared memory admission.
// Usage: The runtime requests Capture before recording and acknowledges it after persistence.
// Related: internal/tools/local/command_archive.go, internal/tools/local/command_live.go.
package local

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"os"
	"syscall"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/tools/local/process"

	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// CommandCapture streams existing logs to the journal before acknowledgement.
func (e *Executor) CommandCapture(ctx context.Context, id string, dst io.Writer) error {
	if _, err := e.commands.Done(id); err != nil {
		return nil
	}
	result, err := e.readCommandResult(id)
	if err != nil {
		return err
	}
	var output process.Output
	if err = json.Unmarshal(result.Content, &output); err != nil {
		return err
	}
	if output.StdoutPath == "" && output.StderrPath == "" {
		return nil
	}
	if output.StdoutCapturedBytes < 0 || output.StderrCapturedBytes < 0 || output.StdoutCapturedBytes > maxArtifactBytes || output.StderrCapturedBytes > maxArtifactBytes {
		return faults.Errorf(diagcatalog.LocalInvalidCapturedLogSize)
	}
	size := int64(output.StdoutCapturedBytes) + int64(output.StderrCapturedBytes)
	release, err := e.commands.ProjectionBudget().Acquire(ctx, size)
	if err != nil {
		return err
	}
	c := e.liveOutputs.command(id)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.captureRelease != nil {
		release()
		return faults.Errorf(diagcatalog.LocalCommandOutputIsAlreadyBorrowedForCommit)
	}
	err = captureJSON(ctx, output, dst)
	if err != nil {
		release()
		return err
	}
	c.captureRelease = release
	return nil
}

// Encode directly into the journal value. Neither channel needs a full intermediate string.
func captureJSON(ctx context.Context, out process.Output, dst io.Writer) error {
	paths := [2]string{out.StdoutPath, out.StderrPath}
	out.StdoutPath, out.StderrPath = "", ""
	texts := [2]string{out.Stdout, out.Stderr}
	out.Stdout, out.Stderr = "", ""
	meta, err := jsonv2.Marshal(struct {
		process.Output
		Stdout string `json:"Stdout,omitempty"`
		Stderr string `json:"Stderr,omitempty"`
	}{Output: out})
	if err != nil {
		return err
	}
	if _, err = dst.Write(meta[:len(meta)-1]); err != nil {
		return err
	}
	for i, key := range []string{`,"Stdout":`, `,"Stderr":`} {
		if _, err = io.WriteString(dst, key); err != nil {
			return err
		}
		if paths[i] == "" {
			part, _ := jsontext.AppendQuote(nil, texts[i])
			if _, err = dst.Write(part); err != nil {
				return err
			}
			continue
		}
		expected := out.StdoutCapturedBytes
		if i == 1 {
			expected = out.StderrCapturedBytes
		}
		if err = appendCapture(ctx, dst, paths[i], expected); err != nil {
			return err
		}
	}
	_, err = io.WriteString(dst, "}")
	return err
}

func appendCapture(ctx context.Context, dst io.Writer, path string, expected int) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	if expected < 0 || expected > maxArtifactBytes {
		return faults.Errorf(diagcatalog.LocalInvalidCapturedLogSize)
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != int64(expected) {
		return faults.Errorf(diagcatalog.LocalCapturedLogChangedBeforeItsDurableRecord)
	}
	if _, err = dst.Write([]byte{'"'}); err != nil {
		return err
	}
	buffer := make([]byte, 64<<10)
	var quoted []byte
	left, carry := expected, 0
	for left > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(file, buffer[carry:carry+min(len(buffer)-carry, left)])
		if err != nil {
			return errors.Join(err, faults.Errorf(diagcatalog.LocalCapturedLogChangedWhileReading))
		}
		left -= n
		total := carry + n
		end := total
		if left > 0 {
			start := total - 1
			for start > 0 && total-start < utf8.UTFMax && !utf8.RuneStart(buffer[start]) {
				start--
			}
			if !utf8.FullRune(buffer[start:total]) {
				end = start
			}
		}
		// AppendQuote preserves the existing replacement policy for malformed UTF-8.
		quoted, _ = jsontext.AppendQuote(quoted[:0], buffer[:end])
		if _, err = dst.Write(quoted[1 : len(quoted)-1]); err != nil {
			return err
		}
		carry = copy(buffer, buffer[end:total])
	}
	after, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(info, after) || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return faults.Errorf(diagcatalog.LocalCapturedLogChangedWhileReading)
	}
	if _, err = dst.Write([]byte{'"'}); err != nil {
		return err
	}
	return ctx.Err()
}
