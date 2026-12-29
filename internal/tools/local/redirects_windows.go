// Purpose: Bind native PowerShell output targets before scheduling or admitting shared writes.
// Pattern: Bounded batch analysis with dispatch-scoped reuse.
// Usage: PowerShell parses input as data, without running the submitted scripts.
// Related: internal/tools/local/outputs.ps1, internal/tools/team/command_admission.go.
package local

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/platform"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local/process"
)

//go:embed outputs.ps1
var analysisScript string

func (e *Executor) shellOutputs(ctx context.Context, calls []tool.Call, _ bool) ([]shellOutput, error) {
	plans := make([]shellOutput, len(calls))
	var scripts []string
	var indexes []int
	for i, c := range calls {
		if c.Name != "execute_command" {
			continue
		}
		parsed, err := e.cachedArguments(c)
		if err != nil {
			continue
		}
		if parsed.outputs != nil {
			plans[i] = *parsed.outputs
			continue
		}
		scripts = append(scripts, parsed.input.Command)
		indexes = append(indexes, i)
	}
	if len(scripts) == 0 {
		return plans, nil
	}
	outputs, err := bindOutputs(ctx, scripts)
	if err != nil {
		return nil, err
	}
	for i, index := range indexes {
		result := outputs[i]
		paths := result.Paths[:0]
		for _, name := range result.Paths {
			if !platform.ValidPath(name) {
				result.Unknown = true
				continue
			}
			paths = append(paths, filepath.Clean(policy.Expand(e.project, e.home, name)))
		}
		result.Paths = paths
		plans[index] = result
		e.arguments.rememberOutputs(calls[index], result)
	}
	return plans, nil
}

// Reuse only the exact validated call and charge its paths to the existing allowance.
func (c *argumentCache) rememberOutputs(call tool.Call, result shellOutput) {
	size := 64 + cap(result.Paths)*16
	for _, name := range result.Paths {
		size += len(name)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := argumentKey{call.Name, call.ID}
	known, ok := c.values[key]
	if !ok || known.outputs != nil || !bytes.Equal(known.raw, call.Arguments) || size > argumentCacheBytes-c.bytes || !argumentSpace.TryAcquire(int64(size)) {
		return
	}
	c.bytes += size
	known.outputs = &result
	c.values[key] = known
}

func bindOutputs(ctx context.Context, scripts []string) ([]shellOutput, error) {
	cmd, cleanup, err := process.ShellCommand(ctx, analysisScript)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	cmd.Dir = filepath.Dir(cmd.Path)
	cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir(), "POWERSHELL_TELEMETRY_OPTOUT=1", "POWERSHELL_UPDATECHECK=Off"}
	for _, key := range []string{"USERPROFILE", "LOCALAPPDATA", "APPDATA", "ProgramFiles", "windir", "SystemDrive"} {
		if v, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+v)
		}
	}
	var request bytes.Buffer
	enc := json.NewEncoder(&request)
	enc.SetEscapeHTML(false)
	if err = enc.Encode(struct{ Commands []string }{scripts}); err != nil {
		return nil, err
	}
	cmd.Stdin = &request
	var result strings.Builder
	cmd.Stdout = &analysisWriter{&result}
	finish, err := platform.StartJob(cmd)
	if err != nil {
		return nil, err
	}
	if err = errors.Join(cmd.Wait(), finish()); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(result.String()))
	plans := make([]shellOutput, len(scripts))
	for i := range plans {
		if err = dec.Decode(&plans[i]); err != nil {
			return nil, err
		}
	}
	if err = dec.Decode(new(any)); err != io.EOF {
		return nil, os.ErrInvalid
	}
	return plans, nil
}

type analysisWriter struct{ out *strings.Builder }

func (w analysisWriter) Write(data []byte) (int, error) {
	if len(data) > argumentCacheBytes-w.out.Len() {
		return 0, io.ErrShortBuffer
	}
	return w.out.Write(data)
}
