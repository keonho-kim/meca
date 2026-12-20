// Purpose: Expose discovery to the script without routing it through tool execution.
// Pattern: Immutable QuickJS bootstrap fragment.
// Usage: The bridge installs a read-only catalog for each isolated program.
// Related: internal/tools/codemode/bridge.go, internal/tools/codemode/discovery.go.
package codemode

const catalogSource = `
	const search = (query = "") => parse(lookup("search", query));
	const describe = name => lookup("describe", name);
	const browse = async (path = "", options = {}) => {
		if (!path) return ["tools","history","runtime", ...(skills ? ["skills"] : []), ...(mcp ? ["mcp"] : [])];
		if (path === "history" || path === "runtime") return describe(path);
		if (path === "tools") return parse(lookup("tools",options.query ?? ""));
		if (path.startsWith("tools/")) return describe(path.slice(6));
		if (path.startsWith("tools.") || path.startsWith('tools["')) return describe(path);
		if (skills && path === "skills") return tools.skill({action:"search",query:options.query,cursor:options.cursor});
		if (mcp && path === "mcp") return tools.mcp({action:"list"});
		const [root, server, group, ...more] = path.split("/");
		if (mcp && root === "mcp" && server && !more.length) {
			const groups = ["tools", "resources", "prompts", "skills"];
			if (groups.includes(group)) {
				const action = group === "tools" && options.query ? "tools/search" : group + "/list";
				return tools.mcp({action, server, params:options});
			}
		}
		throw new ToolError("Unknown catalog path");
	};
	Object.defineProperty(globalThis, "catalog", {value:Object.freeze({search, describe, browse})});
`
