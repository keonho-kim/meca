// Purpose: Own native tool descriptions, input schemas and effects in one immutable catalog.
// Pattern: Declarative tool contracts.
// Usage: Definitions supplies copied schemas; Parse validates against private originals.
// Related: internal/tools/local/catalog/arguments.go, internal/tools/local/catalog/edit_schema.go, internal/tools/local/process/registry.go.
package catalog

import (
	"fmt"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/tools/local/process"
)

type Specification struct {
	Name, Label, description string
	fields                   []toolapi.Parameter
	Effect                   policy.Effect
}

func filePath() toolapi.Parameter {
	return toolapi.Parameter{Name: "path", Description: "Absolute path or path relative to project_root. Shell cd does not change this base.", Kind: toolapi.LiteralPath, Required: true, MaxBytes: 4096}
}
func textField(name, description string, empty bool) toolapi.Parameter {
	return toolapi.Parameter{Name: name, Description: description, Kind: toolapi.Text, Required: true, AllowEmpty: empty, MaxBytes: toolapi.MaxArgumentsBytes}
}

// The private catalog is immutable after package initialization.
var (
	commandCapacityDescription = fmt.Sprintf("Each agent may own up to %d active commands, including path waits, execution and output finalization. ", process.MaxActive)
	catalog                    = buildSpecifications()
)

func buildSpecifications() []Specification {
	specs := []Specification{
		{"view_image", "Viewing image", "View the pixels of a local raster image with the current vision model. Supports PNG/APNG, JPEG/JPG, WebP, GIF, BMP and TIFF by file content. Animated images and multipage TIFF use a representative first frame/page, not the complete animation. Sends the snapshot to the next turn. Paths are absolute or relative to project_root; shell cd does not change the base. This tool does not modify files.", []toolapi.Parameter{filePath()}, policy.Read},

		{"create_directory", "Creating", "Create one directory and missing parents. An existing directory succeeds without changes.", []toolapi.Parameter{filePath()}, policy.Change},
		{"write_file", "Writing", "Write one UTF-8 file exactly as supplied, creating missing parents. Read before replacing an existing file. If the file changed, read it again and reconcile the changes.", []toolapi.Parameter{filePath(), textField("content", "Complete UTF-8 text, including any final newline.", true)}, policy.Change},
		editSpecification(),
		{"patch_file", "Patching", "Ordered unique full-line changes. Start each hunk with @@ alone, then prefix lines with - (old), + (new), or space (context).", []toolapi.Parameter{filePath(), textField("diff", "Exact line hunks.", false)}, policy.Change},
		{"append_file", "Appending", "Add only the new text at EOF of an existing file. Include line breaks.", []toolapi.Parameter{filePath(), textField("content", "Additional text.", false)}, policy.Change},
		{"execute_command", "Running", commandDescription(), []toolapi.Parameter{textField("command", "Complete POSIX shell command. Quote literal paths. This call starts in project_root; a previous call's cd has no effect.", false), {Name: "stdin", Kind: toolapi.Text, AllowEmpty: true, MaxBytes: toolapi.MaxArgumentsBytes, Description: "Text to send to standard input."}, {Name: "service", Kind: toolapi.Boolean, Description: "Temporary service with no workspace writes. Stop by id."}, commandWait("Initial observation only. Zero returns immediately. Omit for the default window.")}, policy.Command},
	}
	specs = append(skillSpecifications(), specs...)
	specs = append(specs, inspectionSpecifications()...)
	specs = append(specs, commandSpecifications()...)
	specs = append(specs, mcpSpecification())
	specs = append(specs, browserSpecifications()...)
	return specs
}

// AvailableDefinitions copies the tool schema for the configured runtime.
func AvailableDefinitions(browser, webFetch bool, servers string) []toolapi.Definition {
	out := make([]toolapi.Definition, 0, len(catalog))
	for _, spec := range catalog {
		if servers == "" && spec.Name == "mcp" {
			continue
		}
		if !browser && (spec.Name == toolapi.BrowserAction || spec.Name == toolapi.BrowserInspect) {
			continue
		}
		if !webFetch && spec.Name == toolapi.WebFetch {
			continue
		}
		d := toolapi.Definition{Native: true, Name: spec.Name, Description: spec.description, Parameters: spec.fields, Effect: spec.Effect, ResultType: resultType(spec.Name)}
		switch spec.Name {
		case "search_skills":
			d.ResultDeclaration = "type SkillMatch={id:string;path:string;title:string;excerpt:string;manualOnly?:boolean};\n"
		case toolapi.BrowserAction:
			d.ArgumentType = browserActions
		case toolapi.BrowserInspect:
			d.ArgumentType = browserViews
		case toolapi.WebFetch:
			d.ArgumentType = "string | {cursor:string}"
		case "mcp":
			d.ArgumentType = modelArguments
			d.ResultDeclaration = mcpDeclaration

			d.Description = "Enabled MCP servers: " + servers + ". Use supplied names. Search only for missing details.\n" + d.Description
		}
		if d.ResultType == "CommandResult" {
			d.ResultDeclaration = commandDeclaration
		}
		out = append(out, d.Clone())
	}
	return out
}

func commandDescription() string {
	return "Run a POSIX shell in project_root with host privileges and no approval prompt. Prefer file tools for inspection and edits. " +
		"Keep work in project_root unless the user requests another destination. Use $MECA_SCRATCH for temporary files and stdin for scripts. " +
		"Group independent commands only. The default observation is 30 seconds. Use background:true to return immediately. " +
		"Pending commands continue running. Use their id with tools.command. " + commandCapacityDescription + commandResultDescription +
		"Inspect partial effects before retrying."
}
