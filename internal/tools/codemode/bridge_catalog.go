// Purpose: Expose discovery to the script without routing it through tool execution.
// Pattern: Immutable workerd bootstrap fragment.
// Usage: The bridge installs a read-only catalog for each isolated program.
// Related: internal/tools/codemode/bridge.go, internal/tools/codemode/discovery.go.
package codemode

const catalogSearch = `catalog(args:{action:"search";query?:string})`
const catalogDescribe = `catalog(args:{action:"describe";path:string})`
const catalogAPI = catalogSearch + `:Promise<ToolResult<Entries<SearchKey>>>;
` +
	catalogDescribe + `:Promise<ToolResult<TextValue>>;
`

const catalogSource = `
	tools.catalog = tools["tools.catalog"] = input => {
		const action = input?.action;
		if (action !== "search" && action !== "describe") throw new ToolError("Use tools.catalog with action search or describe.");
		const field = action === "search" ? "query" : "path";
		if (Object.keys(input).some(key => key !== "action" && key !== field))
			throw new ToolError("Expected action and "+field+" for tools.catalog");
		const text = input[field];
		if (text === undefined && action === "search") return lookup(action, "");
		if (typeof text !== "string") throw new ToolError("Expected a string for "+field);
		return lookup(action, text);
	};
`
