// Purpose: Parse complete local arguments under the catalog's execution acceptance rules.
// Pattern: Native tool input boundary.
// Usage: Executor preparation and parallel-wave classification call Parse.
// Related: internal/tools/local/catalog/catalog.go, internal/agent/tool/arguments.go.
package catalog

import (
	"encoding/json"
	"reflect"
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Arguments struct {
	Fresh              bool `json:"fresh,omitempty"`
	Service            bool `json:"service,omitempty"`
	StartLine, EndLine int
	Server             string          `json:"server"`
	Params             json.RawMessage `json:"params"`
	Action             string          `json:"action"`
	URL                string          `json:"url"`
	Target             string          `json:"target"`
	Value              string          `json:"value"`
	Direction          string          `json:"direction"`
	View               string          `json:"view"`
	Selector           string          `json:"selector"`
	Width              int             `json:"width"`
	Height             int             `json:"height"`
	Pixels             int             `json:"pixels"`
	Depth              int             `json:"depth"`
	SkillID            string          `json:"id"`
	Query              string          `json:"query"`
	Language           string          `json:"language"`
	Cursor             string          `json:"cursor"`
	Limit              *int            `json:"limit,omitempty"`
	CommandID          string          `json:"command_id"`
	WaitSeconds        *int            `json:"wait_seconds,omitempty"`

	Path    string `json:"path"`
	Content string `json:"content"`
	Command string `json:"command"`
	Stdin   string `json:"stdin"`
}

func specification(name string) Specification {
	for _, candidate := range catalog {
		if candidate.Name == name {
			return candidate
		}
	}
	return Specification{}
}

// MatchesParameters reports whether a definition uses this catalog's advertised contract.
func MatchesParameters(definition toolapi.Definition) bool {
	spec := specification(definition.Name)
	return spec.Name != "" && reflect.DeepEqual(spec.fields, definition.Parameters)
}

func Parse(call toolapi.Call) (Specification, Arguments, error) {
	if err := call.CheckIdentity(); err != nil {
		return Specification{}, Arguments{}, err
	}
	spec := specification(call.Name)
	if spec.Name == "" {
		return spec, Arguments{}, faults.Errorf(diagcatalog.CatalogUnknownTool, call.Name)
	}
	values, err := toolapi.ValidateRelated(toolapi.Definition{Name: spec.Name, Parameters: spec.fields}, call.Arguments, func(values toolapi.Values) toolapi.ArgumentError {
		return checkSelection(spec.Name, values)
	})
	if err != nil {
		return spec, Arguments{}, err
	}
	var input Arguments
	for name, value := range values {
		switch name {
		case "start_line":
			input.StartLine = value.(int)
		case "end_line":
			input.EndLine = value.(int)
		case "fresh":
			input.Fresh = value.(bool)
		case "server":
			input.Server = value.(string)
		case "params":
			input.Params = value.(json.RawMessage)
		case "action":
			input.Action = value.(string)
		case "url":
			input.URL = value.(string)
		case "target":
			input.Target = value.(string)
		case "value":
			input.Value = value.(string)
		case "direction":
			input.Direction = value.(string)
		case "view":
			input.View = value.(string)
		case "selector":
			input.Selector = value.(string)
		case "width":
			input.Width = value.(int)
		case "height":
			input.Height = value.(int)
		case "pixels":
			input.Pixels = value.(int)
		case "depth":
			input.Depth = value.(int)
		case "skill":
			selector := value.(string)
			if isSkillPath(selector) {
				input.Path = selector
			} else {
				input.SkillID = selector
			}
		case "id":
			input.SkillID = value.(string)
		case "language":
			input.Language = value.(string)
		case "query":
			input.Query = value.(string)
		case "cursor":
			input.Cursor = value.(string)
		case "limit":
			n := value.(int)
			input.Limit = &n
		case "command_id":
			input.CommandID = value.(string)
		case "service":
			input.Service = value.(bool)
		case "wait_seconds":
			n := value.(int)
			input.WaitSeconds = &n
		case "path":
			input.Path = value.(string)
		case "content", "diff":
			input.Content = value.(string)
		case "stdin":
			input.Stdin = value.(string)
		case "command":
			input.Command = value.(string)
		default:
			return spec, Arguments{}, faults.Errorf(diagcatalog.ToolUnexpectedArgument, spec.Name, name)
		}
	}
	return spec, input, nil
}

func isSkillPath(selector string) bool {
	return strings.Contains(selector, "/") || selector == "SKILL.md" || selector == "." || selector == ".." || selector == "~"
}

// Check presence separately from type so a bad field is never also reported missing.
func checkSelection(name string, v toolapi.Values) toolapi.ArgumentError {
	var issues toolapi.ArgumentError
	require := func(field, expected string) {
		value, ok := v[field]
		if !ok {
			issues.Add(field, expected, "missing")
		} else if value == "" {
			issues.Add(field, expected, "empty")
		}
	}
	omit := func(field, reason string) {
		if v[field] != nil {
			issues.Add(field, reason, "present")
		}
	}
	switch name {
	case "search_skills":
		if v["query"] != nil {
			omit("cursor", "only for catalog pages")
		}
	case "read_file":
		start, _ := v["start_line"].(int)
		end, _ := v["end_line"].(int)
		if v["cursor"] != nil {
			omit("start_line", "omit when continuing a page")
			omit("end_line", "omit when continuing a page")
		}
		if v["start_line"] != nil && start == 0 {
			issues.Add("start_line", "one-based line or -N for the last N lines", "zero")
		}
		if start < 0 {
			omit("end_line", "omit with a negative startLine")
		}
		if end > 0 && end < start {
			issues.Add("end_line", "at or after startLine", "before startLine")
		}
	case "mcp":
		if v["action"] != "tools/call" {
			omit("fresh", "only for tools/call")
		}
		if v["action"] == "list" {
			omit("server", "omit for list")
			omit("params", "omit for list")
		} else if v["action"] != nil {
			require("server", "an enabled MCP server")
			if v["action"] == "tools/call" || v["action"] == "tools/search" {
				require("params", "parameters for this action")
			}
		}
	case toolapi.BrowserAction:
		if v["action"] != "open" {
			omit("path", "only for open")
		}
		switch v["action"] {
		case "open":
			if _, local := v["path"]; local {
				omit("url", "choose path or url")
			} else {
				require("url", "an HTTP(S) URL or a project HTML file via path")
			}
		case "press":
			require("value", "a keyboard key")
		case "scroll":
			require("direction", "up | down | left | right")
		case "fill", "select", "click", "check", "uncheck", "hover", "wait":
			require("target", "an element reference or selector")
			if _, given := v["value"]; !given && (v["action"] == "fill" || v["action"] == "select") {
				issues.Add("value", "a string (empty allowed)", "missing")
			}
		case "viewport":
			require("width", "a viewport width")
			require("height", "a viewport height")
		}
	case toolapi.WebFetch, toolapi.BrowserInspect:
		if v["cursor"] != nil {
			omit("url", "omit when continuing a page")
			omit("view", "omit when continuing a page")
			omit("selector", "omit when continuing a page")
			omit("depth", "omit when continuing a page")
		} else if name == toolapi.WebFetch {
			require("url", "a URL or a cursor")
		} else {
			require("view", "an inspection view or a cursor")
		}
	}
	return issues
}
