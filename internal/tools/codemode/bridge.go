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
	const {Bindings: bindings, Limit: limit, Pending: pendingLimit,
		Console: consoleLimit, Platform: platform, Arch: arch, Directory: cwd, Agent: agentName} = o;
	const lookup = (...args) => invoke("catalog", args, undefined, undefined, false, args[0]);
	const past = (continuation, ...args) => invoke("history", args, undefined, undefined, continuation, args[0] ? "read" : "list");
	const transmit = o.Shared ? input => invoke("swarm", [stringify(input)], undefined, undefined, false, input.action) : null;
	const stringify = JSON.stringify;
	const ToolError = Error;
	const ToolPromise = Promise;
` + hostSource + pageSource + historySource + `
	// Share the original string without serializing a second copy.
 const textView = page => {
  const value=page?.value;
  if(!value || typeof value!=="object" || Object.hasOwn(value,"text"))return page;
  const blocks=value.content ?? value.contents;
  if(Array.isArray(blocks) && blocks.length===1 && typeof blocks[0]?.text==="string" &&
   (blocks[0].type==="text" || (typeof blocks[0].uri==="string" && blocks[0].blob===undefined))) {
   attach(value,"text",{value:blocks[0].text,configurable:true,writable:true});
  }
  return page;
 };
 const tools = Object.create(null);
	const groups = Object.create(null);

	for (let i = 0; i < bindings.length; i++) {
		// Each callable must keep its own native index, including grouped overloads.
		const index = i;
		const {Name: name, Path: path, Actions: actions, IDField: field, Operation: op, Continue: carry, Fields: fields} = bindings[i];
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
			return name==="mcp" ? promise.then(textView) : promise;
		};
		if (actions) {
			const routes = groups[name] ??= Object.create(null);
			const invoke = input => {
				if (name === "app") {
					if (Object.keys(input).some(key => key !== "action" && key !== "args"))
						throw new ToolError("Pass app fields inside args.");
					const args = input.args;
					if (args !== undefined && (!args || typeof args !== "object" || Array.isArray(args)))
						throw new ToolError("App args must be an object.");
					return send(args);
				}
				if (op === "browser_action") return send(input);
				const {action, ...args} = input;
				if (op === "discuss") {
					if ("mentions" in args || "reply_to" in args) throw new ToolError("Use to and replyTo");
					if (args.to !== undefined) args.mentions = Array.isArray(args.to) ? args.to : [args.to];
					if (args.replyTo !== undefined) args.reply_to = args.replyTo;
					delete args.to;
					delete args.replyTo;
				}
				if (op === "execute_command") {
					const {mode} = args;
					if ("wait_seconds" in args || "service" in args || (mode !== undefined && mode !== "service" && mode !== "background"))
						throw new ToolError("Use mode background or service for asynchronous commands.");
					delete args.mode;
					if (mode !== undefined) args.wait_seconds = 0;
					if (mode === "service") args.service = true;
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
					if (Object.hasOwn(args, "view")) throw new ToolError("Use action for tools.web");
					if (action !== "more") args.view = action;
				}
				return send(args);
			};
			for (const key of actions) routes[key] = invoke;
			if (tools[name]) continue;
			tools[name] = input => {
				if (!input || typeof input.action !== "string" || !Object.hasOwn(routes, input.action))
					throw new ToolError("Invalid action for tools."+name+". Use const {status, value} = await tools.catalog({action:'describe',path:'tools."+name+"'}).");
				return routes[input.action](input);
			};
		} else tools[name] = send;
		if (name !== "swarm") Object.defineProperty(tools, path, {value: tools[name]});
	}
	if (o.History) tools.history = tools["tools.history"] = input => historyCall(input);
	if (transmit) {
		const control = tools.swarm;
		tools.swarm = input => {
			if (control && Object.hasOwn(groups.swarm, input?.action)) return control(input);
			return transmit(input);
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
