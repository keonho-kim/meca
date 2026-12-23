// Purpose: Describe the global CLI model command and its actionable failures.
// Pattern: Diagnostic catalog.
// Usage: Startup parsing and model configuration share these messages.
// Related: internal/commands/startup/model_config.go, cmd/meca/model_config.go.
package catalog

const (
	ModelConfigUsage     Message = "meca config [--provider ID] [--model ID] [--endpoint URL]\n            [--thinking on|off|auto] [--thinking-level LEVEL|auto]\n            [--api-key KEY]"
	ModelConfigHelp      Message = "Usage: " + ModelConfigUsage + "\n\nWithout options, show the global default. Supply provider and model for a new connection.\nAn explicit level enables thinking. Use auto to restore provider defaults.\nUse --api-key to save a key. Otherwise MECA reuses a saved key or checks the provider environment at its default endpoint."
	ModelConfigInvalid   Message = "invalid model configuration arguments. Run meca config --help"
	ModelConfigRequired  Message = "set --provider and --model to configure a new provider"
	ModelConfigThinking  Message = "use --thinking on, off or auto. A specific --thinking-level requires thinking on"
	ModelConfigNotFound  Message = "model not found in the provider catalog. Check the model ID and endpoint"
	ModelConfigDiscovery Message = "could not confirm the model with the provider. Check the endpoint, model ID and API key"
	ModelConfigEmpty     Message = "No global model configured. Run meca config --provider ID --model ID"
	ModelConfigConflict  Message = "the global model changed during setup. Check meca config and retry"
)
