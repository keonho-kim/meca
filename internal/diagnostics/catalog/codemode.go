// Purpose: Own code execution, bridge and resource failure messages.
// Pattern: Central diagnostic catalog.
// Usage: The code runtime and agent execution owner report these failures.
// Related: internal/tools/codemode/engine.go, internal/agent/run/codemode.go.
package catalog

const (
	BoardInvalidPost     Message = "Provide a nonempty title and body and an optional recipient name."
	HistoryUnavailable   Message = "No readable result for this session. Choose an entry from history.list().items and call entry.read()."
	HistoryCursor        Message = "Resume the same history entry or list with its next_cursor, or start again without a cursor."
	CompilerInstall      Message = "Cannot install the embedded TypeScript compiler: %w"
	CompilerExecution    Message = "TypeScript compiler failed: %w"
	SearchRuntime        Message = "Cannot prepare native search: %w"
	RuntimeIntegrity     Message = "The embedded runtime failed integrity checks. Check ~/.meca/runtime before retrying."
	CodePreflight        Message = "No operations ran. %s"
	CodeInvalidInput     Message = "code must be nonempty UTF-8 and no larger than %d bytes"
	CodeRuntime          Message = "code execution failed: %s"
	CodeResourceLimit    Message = "code execution exceeded its %s limit"
	CodeInvalidBridge    Message = "invalid code tool bridge request"
	CodeUnknownTool      Message = "code requested unavailable tool %q. Use catalog.search with a keyword to find available tools."
	CodeUnawaited        Message = "code returned with unfinished tool calls; await every tool call before returning"
	CodeUnresolved       Message = "code is waiting on a Promise with no pending work"
	CodeInvalidResult    Message = "code must return a JSON-serializable value: %s"
	CodeDispatchMismatch Message = "code tool dispatcher returned an unknown or missing result"
	CodeModelBoundary    Message = "new model input is available; inspect it before generating the next code"
	CodeNestedTool       Message = "Inside codemode use return await %s."
	CodeSingleCall       Message = "Nothing ran. Send one codemode call now, then continue after its result. Group independent operations with Promise.all. Review new instructions before dependent work."
	CodeOnlyTool         Message = "Call only codemode. Use declared functions inside the script."
)
