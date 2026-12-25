// Purpose: Connect per-script JavaScript bindings to the private IPC protocol.
// Pattern: Immutable module with closures over the current request.
// Usage: The worker bootstrap binds globals before calling the TS7 output.
// Related: internal/tools/codemode/worker.js, internal/tools/codemode/host.go.
package codemode

import _ "embed"

//go:embed worker.js
var bootstrap string

var workerModule = bridgeSource + bootstrap

const bridgeSource = `
function install(o, invoke, write) {
	const {Bindings: bindings, Skills: skills, MCP: mcp, Limit: limit, Pending: pendingLimit,
		Console: consoleLimit, Platform: platform, Arch: arch, Directory: cwd, Agent: agentName} = o;
	const lookup = (...args) => invoke("catalog", args);
	const past = (continuation, ...args) => invoke("history", args, undefined, undefined, continuation);
	const transmit = o.Shared ? (...args) => invoke("swarm", args) : null;
	const stringify = JSON.stringify;
	const ToolError = Error;
	const ToolPromise = Promise;
` + hostSource + pageSource + historySource + `
	const tools = Object.create(null);
	const groups = Object.create(null);

	for (let i = 0; i < bindings.length; i++) {
		// Each callable must keep its own native index, including grouped overloads.
		const index = i;
		const {Name: name, Path: path, Native: native, Keys: keys, Options: optionsAllowed, Actions: actions, IDField: field, Operation: op, Continue: carry, Fields: fields} = bindings[i];
		const send = (args = {}, continuation = false) => {
			if (fields) {
				args = {...args};
				for (const [key, field] of Object.entries(fields)) {
					if (Object.hasOwn(args,field)) throw new ToolError("Use "+key);
					if (Object.hasOwn(args,key)) { args[field]=args[key]; delete args[key]; }
				}
			}
			if (op === "set_work" && Array.isArray(args.domains)) {
				args.domains = args.domains.map(domain => {
					if (Object.hasOwn(domain,"work_ref")) throw new ToolError("Use workRef");
					const {workRef,...rest}=domain;
					return {...rest,work_ref:workRef};
				});
			}
			const promise = invoke("call", null, index, stringify(args), !!carry && continuation);
			if (carry && !continuation) {
				const nextArgs = Object.create(null);
				for (const key of carry) if (args[key] !== undefined) nextArgs[key] = args[key];
				return promise.then(page => iterable(page, cursor => send({...nextArgs,cursor}, true)));
			}
			return promise;
		};
		if (actions) {
			const routes = groups[name] ??= Object.create(null);
			const invoke = input => {
				if (op === "browser_action") return send(input);
				const {action, ...args} = input;
				if (op === "read_team_messages") delete args.source;
				if (op === "discuss") {
					if ("mentions" in args || "reply_to" in args) throw new ToolError("Use to and replyTo");
					if (args.to !== undefined) args.mentions = Array.isArray(args.to) ? args.to : [args.to];
					if (args.replyTo !== undefined) args.reply_to = args.replyTo;
					delete args.to;
					delete args.replyTo;
				}
				if (op === "wait_command") {
					if (Object.hasOwn(args, "wait_seconds")) throw new ToolError("Use action status to inspect or wait for completion.");
					if (action === "status") args.wait_seconds = 0;
				}
				if (field) {
					if (Object.hasOwn(args, field)) throw new ToolError("Use id for tools."+name);
					args[field] = args.id;
					delete args.id;
				}
				if (op === "browser_inspect") {
					if (Object.hasOwn(args, "view")) throw new ToolError("Use action for tools.browser");
					if (action !== "more") args.view = action;
				}
				return send(args);
			};
			for (const key of actions) routes[key] = invoke;
			if (tools[name]) continue;
			tools[name] = input => {
				if (!input || typeof input.action !== "string" || !Object.hasOwn(routes, input.action))
					throw new ToolError("Invalid action for tools."+name+". Use const {status, value} = await catalog.describe('tools."+name+"').");
				return routes[input.action](input);
			};
		} else if (native && name === "web_fetch") {
			tools[name] = (...values) => {
				const [input] = values;
				if (values.length !== 1 || (typeof input !== "string" &&
					(!input || typeof input.cursor !== "string" || Object.keys(input).length !== 1)))
					throw new ToolError("Use tools.web_fetch(url) or tools.web_fetch({cursor}).");
				return send(typeof input === "string" ? {url:input} : input);
			};
		} else if (keys) {
			const limit = keys.length + (optionsAllowed ? 1 : 0);
			tools[name] = (...values) => {
				const options = values[keys.length];
				if (values.length > limit || (options !== undefined &&
					(options === null || typeof options !== "object" || Array.isArray(options)))) {
					throw new ToolError("Invalid arguments for tools." + name);
				}
				const args = {...options};
				if (native && name === "shell") {
					const {background} = args;
					if (Object.hasOwn(args, "wait_seconds") || (background !== undefined && typeof background !== "boolean"))
						throw new ToolError("Use tools.shell(command, {stdin?, background?, service?}).");
					delete args.background;
					if (background || args.service) args.wait_seconds = 0;
				}
				for (let i = 0; i < keys.length; i++) {
					if (Object.hasOwn(args, keys[i])) throw new ToolError("Duplicate " + keys[i]);
					args[keys[i]] = values[i];
				}
				return send(args);
			};
		} else tools[name] = send;
		if (name !== "history" && name !== "swarm") Object.defineProperty(tools, path, {value: tools[name]});
	}
	tools.history = tools["tools.history"] = input => historyCall(input);
	if (transmit) {
		const control = tools.swarm;
		tools.swarm = input => {
			if (control && Object.hasOwn(groups.swarm, input?.action)) return control(input);
			return transmit(stringify(input));
		};
	}
	if (tools.swarm) tools["tools.swarm"] = tools.swarm;
` + catalogSource + `
	return { tick, tools: Object.freeze(tools), serialize(value) {
		const text = stringify(value);
		if (typeof text !== "string") throw new ToolError("unsupported returned JSON value");
		if (text.length > limit || (text.length > limit / 3 && bytes(text).length > limit))
            throw new ToolError("return a smaller JSON result");
        return text;
    }};
}
`
