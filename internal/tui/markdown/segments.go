// Purpose: Bound the live Markdown tree for large independent paragraphs or flat bullet lists.
// Pattern: Source-backed batches with a sparse row directory.
// Usage: RenderResumable selects this path only when block boundaries are unambiguous.
// Related: internal/tui/markdown/plan.go, internal/tui/viewport/markdown_walk.go.
package markdown

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

// Cuts must not change list tightness, continuation lines, HTML or references.
// Keep the normal whole-document parser for mixed or ambiguous Markdown.
func segmentPlan(text string, width, budget int) *Plan {
	const target = 32 << 10
	if len(text) < 4*target || strings.ContainsAny(text, "[<\r") {
		return nil
	}
	body := strings.TrimRight(text, "\n")
	bullets := strings.HasPrefix(body, "- ")
	p := &Plan{width: width}
	start, end := 0, 0
	for line := range strings.SplitSeq(body, "\n") {
		end += len(line) + 1
		if bullets {
			if strings.HasPrefix(line, "- ") {
				line = line[2:]
			} else if end <= len(body) {
				return nil
			}
		} else if line == "" {
			continue
		}
		// An unindented word or inline emphasis cannot open a nested block.
		if line == "" || !paragraphStart(line) {
			return nil
		}
		if end-start < target || end >= len(body) {
			continue
		}
		if bullets && !strings.HasPrefix(body[end:], "- ") || !bullets && body[end] != '\n' {
			continue
		}
		p.blocks = append(p.blocks, planBlock{source: text[start : end-1]})
		if !bullets {
			p.blocks = append(p.blocks, planBlock{rows: 1})
		}
		start = end
	}
	if start == 0 {
		return nil
	}
	if last := strings.TrimLeft(body[start:], "\n"); last != "" {
		p.blocks = append(p.blocks, planBlock{source: last})
	}
	if trailing := len(text) - len(body); trailing > 0 {
		p.blocks = append(p.blocks, planBlock{rows: trailing})
	}
	p.retained = int(unsafe.Sizeof(*p)) + cap(p.blocks)*int(unsafe.Sizeof(planBlock{}))
	if p.retained > budget {
		return nil
	}
	// Keep at most two small syntax trees live, regardless of document size.
	remaining := budget - p.retained
	var sizes [2]int
	var group sync.WaitGroup
	for i := range sizes {
		group.Go(func() {
			blocks := p.blocks[i*len(p.blocks)/2 : (i+1)*len(p.blocks)/2]
			sizes[i] = prepareSegments(blocks, width, remaining/2)
		})
	}
	group.Wait()
	p.retained += sizes[0] + sizes[1]
	for i := range p.blocks {
		p.blocks[i].start = p.rows
		p.rows += p.blocks[i].rows
	}
	return p
}

func prepareSegments(blocks []planBlock, width, budget int) int {
	var last string
	var packed *Packed
	rows, used := 0, 0
	for i := range blocks {
		b := &blocks[i]
		if b.source == "" {
			continue
		}
		b.source = strings.TrimLeft(b.source, "\n")
		if b.source != last {
			last = b.source
			packed, rows = measureSegment(last, width, budget-used)
			if packed != nil {
				used += packed.RetainedBytes()
			}
		}
		b.rows = rows
		if packed != nil {
			b.packed, b.source = packed, ""
		}
	}
	return used
}

// Count rows and collect styles in the same traversal. When storage fills,
// only the row count is needed to locate future windows.
func measureSegment(source string, width, budget int) (*Packed, int) {
	p := &packedCollector{budget: budget}
	rows := 0
	ok := Walk(source, width, func(line Line) bool {
		rows++
		if p != nil && !p.add([]Line{line}) {
			p = nil
		}
		return true
	})
	if !ok {
		return nil, len(literal(source))
	}
	if p == nil || !p.blanks() {
		return nil, rows
	}
	p.value.text = p.text.String()
	p.value.retained = p.weight()
	return &p.value, rows
}

func paragraphStart(line string) bool {
	first, _ := utf8.DecodeRuneInString(strings.TrimLeft(line, "*"))
	return unicode.IsLetter(first)
}
