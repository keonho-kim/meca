// Purpose: Own code execution, bridge and resource failure messages.
// Pattern: Central diagnostic catalog.
// Usage: The code runtime and agent execution owner report these failures.
// Related: internal/tools/codemode/engine.go, internal/agent/run/codemode.go.
package catalog

const (
	BoardStatusScope       Message = "A child can inspect only its own assignment. Omit task when requesting status."
	BoardStatusUnavailable Message = "Assignment status is unavailable in this session."
	BoardInvalidPost       Message = "Use a nonempty message. Workers can ask the parent or share with a different task. Only the parent can instruct workers."
	HistoryUnavailable     Message = "No readable result for this session. Use const {status, value} = await tools.history({action:'list'}) and copy a ref from value.entries."
	HistoryCursor          Message = "Resume the same history entry or list with value.nextCursor, or start again without a cursor."
	CompilerInstall        Message = "Cannot install the embedded TypeScript compiler: %w"
	CompilerExecution      Message = "TypeScript compiler failed: %w"
	SearchRuntime          Message = "Cannot prepare native search: %w"
	SearchFailed           Message = "Cannot search this project path. Check its type and read permissions."
	SearchPattern          Message = "Check the ast-grep language and use a single valid syntax pattern."
	SearchOutput           Message = "The search engine returned an invalid match."
	RuntimeIntegrity       Message = "The embedded runtime failed integrity checks. Check ~/.meca/runtime before retrying."
	CodePreflight          Message = "No operations ran. %s"
	CodeInvalidInput       Message = "code must be nonempty UTF-8 and no larger than %d bytes"
	CodeWorkerStart        Message = "cannot start bundled workerd (check platform requirements and runtime permissions): %v"
	CodeRuntime            Message = "code execution failed: %s"
	CodeResourceLimit      Message = "code execution exceeded its %s limit"
	CodeInvalidBridge      Message = "invalid code tool bridge request"
	CodeUnknownTool        Message = "code requested unavailable tool %q. Use const {status, value} = await tools.catalog({action:\"search\", query}) and check value.entries."
	CodeUnawaited          Message = "code returned with unfinished tool calls; await every tool call before returning"
	CodeUnresolved         Message = "code is waiting on a Promise with no pending work"
	CodeInvalidResult      Message = "code must return a JSON-serializable value: %s"
	CodeDispatchMismatch   Message = "code tool dispatcher returned an unknown or missing result"
	CodeModelBoundary      Message = "new model input is available; inspect it before generating the next code"
	CodeNestedTool         Message = "Inside codemode use %s. Destructure its result into {status, value}."
	CodeSingleCall         Message = "Nothing ran. Send one codemode call now, then continue after its result. Group independent operations with Promise.all. Review new instructions before dependent work."
	CodeOnlyTool           Message = "Call only codemode. Use declared functions inside the script."
)
