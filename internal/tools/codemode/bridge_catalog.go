// Purpose: Expose discovery to the script without routing it through tool execution.
// Pattern: Immutable workerd bootstrap fragment.
// Usage: The bridge installs a read-only catalog for each isolated program.
// Related: internal/tools/codemode/bridge.go, internal/tools/codemode/discovery.go.
package codemode

const catalogSource = `
	const search = (query = "") => lookup("search", query);
	const describe = name => lookup("describe", name);
	Object.defineProperty(globalThis, "catalog", {value:Object.freeze({search, describe})});
`
