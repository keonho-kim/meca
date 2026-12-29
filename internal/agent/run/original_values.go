// Purpose: Identify recoverable values without retaining copies of tool responses.
// Pattern: Script-local fingerprints over decoded text and complete ordered arrays.
// Usage: Index masked observations at commit, then match the final model projection.
// Related: internal/agent/run/returned_text.go, internal/agent/run/code_history.go.
package run

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"encoding/json/jsontext"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	"github.com/keonho-kim/meca/internal/tools/rtk"
)

type fingerprint struct {
	array, object bool
	hash          [sha256.Size]byte
}

type originals map[fingerprint]*original

type original struct {
	ref      string
	lossless bool
	preview  []byte
}

// Visit the innermost large arrays and individual large strings. Array
// formatting may change across JSON.stringify, but order, keys, numeric
// spellings and the distinction between an array and a string must survive.
func visitValues(body []byte, visit func(start, end int, key fingerprint, data []byte)) bool {
	if len(body) < rtk.MinBytes {
		return true
	}
	d := jsontext.NewDecoder(bytes.NewBuffer(body))
	var scratch jsontext.Value
	var arrays []int
	// A structured response can consist entirely of small fields.
	// Track spans, visiting the innermost qualifying object once.
	var objects []int
	lastEnd := 0
	for d.PeekKind() != 0 {
		switch d.PeekKind() {
		case '"':
			raw, err := d.ReadValue()
			if err != nil {
				return false
			}
			if kind, n := d.StackIndex(d.StackDepth()); kind == '{' && n%2 == 1 {
				// Diagnostic channels can carry the same bytes as stdout.
				switch string(raw) {
				case `"stderr"`, `"warning"`, `"warnings"`, `"error"`:
					if d.SkipValue() != nil {
						return false
					}
					lastEnd = int(d.InputOffset())
				}
				continue
			}
			if len(raw) < rtk.MinBytes {
				continue
			}
			scratch, err = jsontext.AppendUnquote(scratch[:0], raw)
			if err != nil {
				return false
			}
			if len(scratch) < rtk.MinBytes || len(scratch) > codemode.MaxResultBytes {
				continue
			}
			end := int(d.InputOffset())
			visit(end-len(raw), end, fingerprint{hash: sha256.Sum256(scratch)}, scratch)
		case '{':
			if _, err := d.ReadToken(); err != nil {
				return false
			}
			objects = append(objects, int(d.InputOffset())-1)
		case '}':
			if _, err := d.ReadToken(); err != nil || len(objects) == 0 {
				return false
			}
			start, end := objects[len(objects)-1], int(d.InputOffset())
			objects = objects[:len(objects)-1]
			if len(arrays) > 0 || start < lastEnd || end-start < rtk.MinBytes || end-start > codemode.MaxResultBytes {
				continue
			}
			lastEnd = end
			data := body[start:end]
			visit(start, end, fingerprint{object: true, hash: sha256.Sum256(data)}, data)
		case '[':
			if _, err := d.ReadToken(); err != nil {
				return false
			}
			arrays = append(arrays, int(d.InputOffset())-1)
		case ']':
			_, count := d.StackIndex(d.StackDepth())
			if _, err := d.ReadToken(); err != nil || len(arrays) == 0 {
				return false
			}
			start, end := arrays[len(arrays)-1], int(d.InputOffset())
			arrays = arrays[:len(arrays)-1]
			if count < 2 || start < lastEnd || end-start < rtk.MinBytes || end-start > codemode.MaxResultBytes {
				continue
			}
			lastEnd = end
			data := body[start:end]
			if bytes.ContainsAny(data, "\\\n\r\t ") {
				scratch = append(scratch[:0], data...)
				if scratch.Format() != nil {
					return false
				}
				data = scratch
			}
			if len(data) >= rtk.MinBytes {
				visit(start, end, fingerprint{array: true, hash: sha256.Sum256(data)}, data)
			}
		default:
			if _, err := d.ReadToken(); err != nil {
				return false
			}
		}
	}
	return true
}

// Only stable successes have a preview. For commands, index stdout alone
// so warnings and error streams stay intact, including on History reads.
func (c *codeExecution) remember(raw []byte, ref string, proc *tool.ProcessOutcome) {
	if len(raw) < rtk.MinBytes || len(c.images) != 0 || ref == "" {
		return
	}
	if proc != nil && (proc.Status != "exited" || proc.ExitCode != 0 || proc.Truncated) {
		return
	}
	lease := processmemory.NewPayloadLease()
	defer lease.Close()
	if lease.Resize(len(raw)*4) != nil {
		return
	}
	var result struct {
		Status string
		Value  struct {
			Truncated, IsError bool
			State              string
			ExitCode           *int
			Stdout             json.RawMessage
		}
	}
	if json.Unmarshal(raw, &result) != nil || result.Status != "ok" || result.Value.Truncated || result.Value.IsError {
		return
	}
	v := result.Value
	if proc != nil || v.ExitCode != nil && v.State != "" {
		if v.State != "exited" || v.ExitCode == nil || *v.ExitCode != 0 {
			return
		}
		raw = v.Stdout
	}
	visitValues(raw, func(_, _ int, k fingerprint, _ []byte) {
		if c.verbatim == nil {
			c.verbatim = make(originals)
		}
		if _, known := c.verbatim[k]; !known {
			c.verbatim[k] = &original{ref: ref}
		}
	})
}

// Only projections we built can certify a complete display. A mixed
// result keeps the ordinary recovery links if any value was shortened.
func (sources originals) complete() bool {
	found := false
	for _, src := range sources {
		if len(src.preview) == 0 {
			continue
		}
		if !src.lossless {
			return false
		}
		found = true
	}
	return found
}
