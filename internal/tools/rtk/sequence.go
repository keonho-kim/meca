// Purpose: Describe complete repeated or regularly numbered lines without dropping records.
// Pattern: Single-pass verification of a candidate inferred from the first two lines.
// Usage: Try Sequence before the optional RTK pipe on masked multiline text.
// Related: internal/tools/rtk/pipe.go, internal/agent/run/returned_text.go.
package rtk

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

type lineSequence struct {
	Lines   int     `json:"lines"`
	Repeat  *string `json:"repeat,omitempty"`
	Pattern string  `json:"pattern,omitempty"`

	Separator string `json:"separator"`
	Final     bool   `json:"finalSeparator"`
}

// Sequence returns a lossless JSON description or an empty string. Decimal
// strings preserve the minimum width of a zero-padded, inclusive range.
func Sequence(text string) string {
	first, _, ok := strings.Cut(text, "\n")
	if !ok || strings.IndexByte(text, 0) >= 0 {
		return ""
	}
	sep := "\n"
	if strings.HasSuffix(first, "\r") {
		sep = "\r\n"
	}
	body, final := strings.CutSuffix(text, sep)
	first, rest, ok := strings.Cut(body, sep)
	if !ok || strings.ContainsAny(first, "\r\n") || !utf8.ValidString(first) {
		return ""
	}
	second, _, _ := strings.Cut(rest, sep)
	s := lineSequence{Lines: 1, Separator: sep, Final: final}
	if first == second {
		repeated := first
		s.Repeat = &repeated
		for line := range strings.SplitSeq(rest, sep) {
			if line != first {
				return ""
			}
			s.Lines++
		}
	} else if !s.numbered(first, second, rest) {
		return ""
	}
	encoded, err := json.Marshal(s)
	if err != nil || len(encoded) >= len(text)*3/4 {
		return ""
	}
	return string(encoded)
}

func digit(b byte) bool { return '0' <= b && b <= '9' }

// A line can have several independent changing numbers, for example a
// source location and an identifier. Literal context must match on every row.
type numberField struct {
	prefix, from, to string
	numbers          progression
}

var escapeLiteral = strings.NewReplacer(`\`, `\\`, `{`, `\{`, `}`, `\}`)

func decimal(text string) (string, string) {
	n := 0
	for n < len(text) && digit(text[n]) {
		n++
	}
	return text[:n], text[n:]
}

func (s *lineSequence) numbered(first, second, rest string) bool {
	var parts []numberField
	for first != second {
		start := 0
		for start < min(len(first), len(second)) && first[start] == second[start] {
			start++
		}
		for start > 0 && digit(first[start-1]) {
			start--
		}
		part := numberField{prefix: first[:start]}
		part.from, first = decimal(first[start:])
		if start >= len(second) || !digit(second[start]) || !part.numbers.add(part.from) {
			return false
		}
		_, second = decimal(second[start:])
		// Stop if even the numeric descriptors would dwarf the source.
		if (len(parts)+1)*96 > len(rest) {
			return false
		}
		parts = append(parts, part)
	}
	suffix := first
	for line := range strings.SplitSeq(rest, s.Separator) {
		for i := range parts {
			p := &parts[i]
			tail, ok := strings.CutPrefix(line, p.prefix)
			if !ok {
				return false
			}
			p.to, line = decimal(tail)
			if len(p.to) < len(p.from) || len(p.to) > len(p.from) && p.to[0] == '0' || !p.numbers.add(p.to) {
				return false
			}

		}
		if line != suffix {
			return false
		}
		s.Lines++
	}
	// Keep the complete line recognizable. All ranges advance together.
	var view strings.Builder
	for _, p := range parts {
		view.WriteString(escapeLiteral.Replace(p.prefix))
		view.WriteString("{" + p.from + ".." + p.to + ".." + strconv.FormatUint(p.numbers.Step, 10) + "}")
	}
	view.WriteString(escapeLiteral.Replace(suffix))
	s.Pattern = view.String()
	return true
}

// The second number proposes a step. Every subsequent number must prove it.
// Comparing before subtracting prevents wraparound near the integer limit.
type progression struct {
	From    uint64 `json:"from"`
	To      uint64 `json:"to"`
	Step    uint64 `json:"step"`
	started bool
}

func (p *progression) add(digits string) bool {
	n, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		return false
	}
	if !p.started {
		p.From, p.To, p.started = n, n, true
		return true
	}
	if n <= p.To {
		return false
	}
	step := n - p.To
	if p.Step != 0 && step != p.Step {
		return false
	}
	p.To, p.Step = n, step
	return true
}
