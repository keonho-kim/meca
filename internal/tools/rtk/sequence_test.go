// Purpose: Verify lossless sequence previews and fallback on irregular observations.
// Pattern: Round-trip checks over numbered and repeated lines.
// Usage: go test ./internal/tools/rtk.
// Related: internal/tools/rtk/sequence.go.
package rtk

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestSequence(t *testing.T) {
	var list strings.Builder
	for i := 932; i <= 1020; i++ {
		fmt.Fprintf(&list, "logs/2025/기록-%04d.txt\r\n", i)
	}
	var stride strings.Builder
	for i := 8; i < 1000; i += 13 {
		fmt.Fprintf(&stride, "%d:source-{%04d}.log\\path{2..8..2}\n", (i-8)/13+1, i)
	}
	for _, body := range []string{stride.String(), list.String(), strings.Repeat("same line\n", 80) + "same line"} {
		var s lineSequence
		if err := json.Unmarshal([]byte(Sequence(body)), &s); err != nil {
			t.Fatal(err)
		}
		var rows []string
		if s.Repeat != nil {
			for range s.Lines {
				rows = append(rows, *s.Repeat)
			}
		} else {
			token := regexp.MustCompile(`\\[{}\\]|\{([0-9]+)\.\.([0-9]+)\.\.([0-9]+)\}`)
			for i := range s.Lines {
				rows = append(rows, token.ReplaceAllStringFunc(s.Pattern, func(piece string) string {
					if piece[0] == '\\' {
						return piece[1:]
					}
					parts := token.FindStringSubmatch(piece)
					first, _ := strconv.Atoi(parts[1])
					last, _ := strconv.Atoi(parts[2])
					step, _ := strconv.Atoi(parts[3])
					if step == 0 || last-first != (s.Lines-1)*step {
						t.Fatal("wrong inclusive range")
					}
					return fmt.Sprintf("%0*d", len(parts[1]), first+i*step)
				}))
			}
		}
		restored := strings.Join(rows, s.Separator)
		if s.Final {
			restored += s.Separator
		}
		if restored != body {
			t.Fatal("sequence changed the original")
		}
	}
	for _, change := range []string{"", "1002", "01000", "1000\n"} {
		if Sequence(strings.Replace(list.String(), "1000", change, 1)) != "" {
			t.Fatal("accepted an irregular record")
		}
	}
}
