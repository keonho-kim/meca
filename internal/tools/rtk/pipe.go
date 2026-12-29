// Purpose: Summarize masked observation text with the bundled RTK OSS stdin filter.
// Pattern: Optional, non-queued subprocess with no command execution or persistent state.
// Usage: Code Mode offers masked previews with recoverable originals.
// Related: internal/agent/run/code_preview.go, devtools/cmd/tsbundle/rtk.go.
package rtk

import (
	"context"
	_ "embed"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/nativeruntime"
	"github.com/keonho-kim/meca/internal/processmemory"
)

//go:embed LICENSE
var license []byte

var binary = nativeruntime.Binary{Name: "rtk-oss", File: "rtk", Digest: digest, Compressed: compressed, Notices: map[string][]byte{"LICENSE": license}}

// Bound burst work across peers. There is no resident subprocess or queue.
var busy = make(chan struct{}, 4)

func Prune(root *os.Root) { binary.Prune(root) }

// MinBytes keeps small outputs off the subprocess path.
const MinBytes = 2048

// pipe returns an empty string when the caller should use the original.
// Never queue a model decision behind another session's optional filter.
func pipe(ctx context.Context, text string) string {
	select {
	case busy <- struct{}{}:
		defer func() { <-busy }()
	default:
		return ""
	}
	if len(busy) > 1 {
		if pressured, _ := processmemory.Pressure(); pressured || processmemory.CodePressure() {
			return ""
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	path, err := binary.Resolve(ctx, home)
	if err != nil {
		return ""
	}
	// This deadline applies only to a disposable preview, after the operation finished.
	child, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	cmd := exec.CommandContext(child, path, "pipe")
	cmd.Dir = filepath.Dir(path)
	cmd.Env = []string{"HOME=/var/empty", "RTK_TELEMETRY_DISABLED=1", "RTK_DB_PATH=:memory:", "RTK_TEE=0", "RTK_RECALL=0", "RTK_NO_TOML=1"}
	if runtime.GOOS == "windows" {
		cmd.Env[0] = "HOME=" + cmd.Dir
		cmd.Env = append(cmd.Env, "USERPROFILE="+cmd.Dir, "LOCALAPPDATA="+cmd.Dir, "APPDATA="+cmd.Dir)
	}
	cmd.Stdin = strings.NewReader(text)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return ""
	}
	defer pipe.Close()
	if cmd.Start() != nil {
		return ""
	}
	release := processmemory.Track(cmd.Process)
	defer release()
	// Reject a marginal reduction before retaining or encoding the whole output.
	limit := len(text) * 3 / 4
	data := make([]byte, limit)
	n, err := io.ReadFull(pipe, data)
	if err != io.ErrUnexpectedEOF {
		cancel()
	}
	if cmd.Wait() != nil || err != io.ErrUnexpectedEOF || !utf8.Valid(data[:n]) {
		return ""
	}
	data = data[:n]
	return strings.TrimSpace(string(data))
}
