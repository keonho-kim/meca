// Purpose: Resolve one-based line starts from either end of an open file.
// Pattern: Bounded directional scan without building a line index.
// Usage: Inspection resolves a range once, then continues by verified cursor.
// Related: internal/tools/local/inspection.go.
package local

import (
	"bytes"
	"context"
	"io"
)

// Ignore the final separator when counting back from EOF. A blank line
// before it is still a real line. The caller handles masking and UTF-8.
func lineStart(ctx context.Context, f io.ReaderAt, size int64, line int) (int64, error) {
	reverse := line < 0
	n := line - 1
	if reverse {
		n = -line
	}
	buf := make([]byte, min(size, 32<<10))
	for read := int64(0); read < size; {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		part := buf[:min(int64(len(buf)), size-read)]
		pos := read
		if reverse {
			pos = size - read - int64(len(part))
		}
		if _, err := f.ReadAt(part, pos); err != nil {
			return 0, err
		}
		read += int64(len(part))
		if reverse && read == int64(len(part)) && part[len(part)-1] == '\n' {
			part = part[:len(part)-1]
		}
		if count := bytes.Count(part, []byte{'\n'}); count < n {
			n -= count
			continue
		} else if reverse {
			n = count - n + 1
		}
		index := -1
		for ; n > 0; n-- {
			index += 1 + bytes.IndexByte(part[index+1:], '\n')
		}
		return pos + int64(index+1), nil
	}
	if reverse {
		return 0, nil
	}
	return size, nil
}
