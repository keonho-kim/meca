// Purpose: Execute Unicode PowerShell commands without consuming their stdin.
// Pattern: Build-selected platform adapter.
// Usage: Prefer PowerShell 7 and fall back to the built-in Windows PowerShell. Long commands use an owned private file.
// Related: internal/tools/local/process/run.go.
package process

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/keonho-kim/meca/internal/filemeta"
	"github.com/keonho-kim/meca/internal/platform"
)

const preamble = `[Console]::InputEncoding = [Console]::OutputEncoding = $OutputEncoding = [Text.UTF8Encoding]::new($false)
`

func ShellCommand(ctx context.Context, text string) (*exec.Cmd, func(), error) {
	path, err := exec.LookPath("pwsh.exe")
	if err != nil || !filepath.IsAbs(path) {
		path, err = platform.WindowsPowerShell()
	}
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {}
	// Leave room for the executable path, options and UTF-16/base64 expansion.
	text += "\nif (-not $?) { if ($LASTEXITCODE) { exit $LASTEXITCODE }; exit 1 }"
	if len(path)+128+base64.StdEncoding.EncodedLen(2*(len(preamble)+len(text))) >= 32767 {
		f, err := os.CreateTemp("", "meca-command-*")
		if err != nil {
			return nil, nil, err
		}
		cleanup = func() { _ = os.Remove(f.Name()) }
		if err = filemeta.Protect(f.Name(), false); err == nil {
			info, statErr := f.Stat()
			switch {
			case statErr != nil:
				err = statErr
			case !filemeta.Private(f.Name(), info):
				err = os.ErrPermission
			default:
				_, err = f.WriteString(text)
			}
		}
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		text = ". ([scriptblock]::Create([IO.File]::ReadAllText('" + strings.ReplaceAll(f.Name(), "'", "''") + "')))"
	}
	units := utf16.Encode([]rune(preamble + text))
	bytes := make([]byte, len(units)*2)
	for i, v := range units {
		binary.LittleEndian.PutUint16(bytes[2*i:], v)
	}
	return exec.CommandContext(ctx, path, "-NoLogo", "-NonInteractive", "-NoProfile", "-OutputFormat", "Text", "-EncodedCommand", base64.StdEncoding.EncodeToString(bytes)), cleanup, nil
}

func launch(cmd *exec.Cmd) (func() error, error) { return platform.StartJob(cmd) }
