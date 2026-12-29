// Purpose: Build deterministic code-mode model calls for cross-layer integration fixtures.
// Pattern: Test fixture builder, imported only by tests.
// Usage: Runtime, transport, terminal and team tests describe the host operations their scripted model requests.
// Related: internal/agent/tool/call.go, internal/agent/run/codemode_test.go.
package modeltest

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
)

// Observe exercises the automatic result fallback when the script returns nothing.
func Observe(call tool.Call) tool.Call {
	body, _ := json.Marshal(map[string]string{"code": "await " + expression(call) + ";"})
	return tool.Call{ID: call.ID, Name: codemode.Name, Arguments: body}
}

func Calls(calls []tool.Call) []tool.Call {
	if len(calls) == 0 {
		return nil
	}
	parts := make([]string, len(calls))
	for i, call := range calls {
		parts[i] = expression(call)
	}
	code := "return await " + parts[0] + ";"
	if len(parts) > 1 {
		code = "return await Promise.all([" + strings.Join(parts, ",") + "]);"
	}
	body, _ := json.Marshal(map[string]string{"code": code})
	return []tool.Call{{ID: calls[0].ID, Name: "codemode", Arguments: body}}
}

// Fixtures describe the host operation; the simulated model uses its public signature.
func expression(call tool.Call) string {
	route := tool.NativeAction(call.Name)
	if call.Name == "mcp" {
		return fmt.Sprintf("tools.mcp(%s)", call.Arguments)
	}
	if route.Group == "" {
		return fmt.Sprintf("tools.app({action:%q,args:%s})", call.Name, call.Arguments)
	}
	args := map[string]json.RawMessage{}
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		panic(err)
	}
	if route.Verb != "" {
		args["action"], _ = json.Marshal(route.Verb)
	}
	for name, raw := range args {
		key := route.PublicField(name)
		if key != "" && key != name && key != "mode" {
			args[key] = raw
			delete(args, name)
		}
	}
	if call.Name == "execute_command" && string(args["wait_seconds"]) == "0" {
		delete(args, "wait_seconds")
		args["mode"] = json.RawMessage(`"background"`)
		if string(args["service"]) == "true" {
			delete(args, "service")
			args["mode"] = json.RawMessage(`"service"`)
		}
	}
	if call.Name == tool.BrowserInspect && args["action"] == nil {
		args["action"] = json.RawMessage(`"more"`)
	}
	body, _ := json.Marshal(args)
	return fmt.Sprintf("tools.%s(%s)", route.Group, body)
}
