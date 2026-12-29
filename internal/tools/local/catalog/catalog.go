// Purpose: Own native tool descriptions, input schemas and effects in one immutable catalog.
// Pattern: Declarative tool contracts.
// Usage: AvailableDefinitions copies enabled contracts. Parse validates against private originals.
// Related: internal/tools/local/catalog/arguments.go, internal/tools/local/process/registry.go.
package catalog

import (
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
)

// Specification is the execution metadata exposed after argument validation.
type Specification struct {
	Name, Label string
	Effect      policy.Effect
}

type operation struct {
	label string
	toolapi.Definition
}

func filePath() toolapi.Parameter {
	return toolapi.Parameter{Name: "path", Description: "Absolute path or path relative to project_root. Shell cd does not change this base.", Kind: toolapi.LiteralPath, Required: true, MaxBytes: 4096}
}
func textField(name, description string, empty bool) toolapi.Parameter {
	return toolapi.Parameter{Name: name, Description: description, Kind: toolapi.Text, Required: true, AllowEmpty: empty, MaxBytes: toolapi.MaxArgumentsBytes}
}

// The private catalog is immutable after package initialization.
var catalog = buildSpecifications()

func buildSpecifications() []operation {
	ops := skillSpecifications()
	ops = append(ops, fileSpecifications()...)
	ops = append(ops, inspectionSpecifications()...)
	ops = append(ops, commandSpecifications()...)
	ops = append(ops, mcpSpecification(), desktopSpecification())
	ops = append(ops, browserSpecifications()...)
	for i := range ops {
		ops[i].Native = true
	}
	return ops
}

// ProcessControl identifies controls that must bypass ordinary workspace work.
func ProcessControl(name string) bool {
	op := specification(name)
	return op != nil && op.Effect == policy.ProcessControl
}

func specification(name string) *operation {
	for i := range catalog {
		if catalog[i].Name == name {
			return &catalog[i]
		}
	}
	return nil
}

// Capabilities snapshots installed tools for one local executor.
type Capabilities struct {
	Browser, WebFetch, Desktop bool
	Servers                    string
}

// AvailableDefinitions returns independent copies of the enabled contracts.
func AvailableDefinitions(c Capabilities) []toolapi.Definition {
	out := make([]toolapi.Definition, 0, len(catalog))
	for i := range catalog {
		op := &catalog[i]
		if !c.Desktop && op.Name == toolapi.Desktop || c.Servers == "" && op.Name == "mcp" ||
			!c.Browser && (op.Name == toolapi.BrowserAction || op.Name == toolapi.BrowserInspect) ||
			!c.WebFetch && op.Name == toolapi.WebFetch {
			continue
		}
		d := op.Clone()
		if op.Name == "mcp" {
			d.Description = "MCP servers: " + c.Servers + ". " + d.Description
		}
		out = append(out, d)
	}
	return out
}
