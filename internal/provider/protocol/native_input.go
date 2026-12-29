// Purpose: Parse parent request DTOs into cache-free native dialect inputs without copying opaque bodies.
// Pattern: Concrete request-value adapter.
// Usage: Native full and cached request paths share this conversion before dialect encoding.
// Related: internal/provider/protocol/input.go, internal/provider/protocol/native/input.go.
package protocol

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/protocol/native"
)

// Dialects with a separate system field preserve the same message order.
func systemMessages(messages []Message) []string {
	var system []string
	for i := range messages {
		if messages[i].Role == "system" {
			text, _ := messages[i].Content.(string)
			system = append(system, text)
		}
	}
	return system
}

func nativeMessage(message Message) (native.Input, error) {
	calls, err := message.functionCalls()
	if err != nil {
		return native.Input{}, err
	}
	value := native.Input{Role: message.Role, ToolCallID: message.ToolCallID, ToolName: message.ToolName, Calls: calls, State: message.continuation}
	switch content := message.Content.(type) {
	case string:
		value.Text = content
	case []native.ContentPart:
		value.Parts = content
	case nil:
	default:
		return value, faults.Errorf(diagcatalog.ProtocolNativeMessageRequiresTextOrImageParts)
	}
	return value, nil
}
