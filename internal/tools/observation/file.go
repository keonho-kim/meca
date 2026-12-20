// Purpose: Resume a file, directory or skill reference at its observed version.
// Pattern: Stateless cursor for a revision, byte or entry position and optional line range.
// Usage: ParseFileCursor accepts an empty cursor on the initial read.
// Related: internal/tools/local/inspection.go, internal/tools/skilltool/read.go.
package observation

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type FileCursor struct {
	Revision  string
	Offset    int64
	Remaining int
}

// Encode packs the SHA-256 revision and page position without retaining a session entry.
func (p FileCursor) Encode() string {
	var data [44]byte
	if p.Offset == 0 {
		return ""
	}
	if _, err := hex.Decode(data[:32], []byte(p.Revision)); err != nil {
		return ""
	}
	binary.BigEndian.PutUint64(data[32:], uint64(p.Offset))
	binary.BigEndian.PutUint32(data[40:], uint32(p.Remaining))
	return base64.RawURLEncoding.EncodeToString(data[:])
}

func ParseFileCursor(value string) (FileCursor, error) {
	if value == "" {
		return FileCursor{}, nil
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err == nil && len(data) == 44 {
		pos := int64(binary.BigEndian.Uint64(data[32:]))
		remaining := int(binary.BigEndian.Uint32(data[40:]))
		if pos > 0 && pos < 1<<53 && remaining < 1<<31 {
			return FileCursor{hex.EncodeToString(data[:32]), pos, remaining}, nil
		}
	}
	return FileCursor{}, fault.New(diag.InvalidArgument, diag.InvalidFileOffset)
}
