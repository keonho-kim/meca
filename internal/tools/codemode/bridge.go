// Purpose: Compile only the fixed host bridge once for this process and QuickJS version.
// Pattern: Immutable bytecode shared by isolated VM instances.
// Usage: runtime.install passes capability data after evaluating the trusted factory.
// Related: internal/tools/codemode/runtime.go, internal/tools/codemode/engine.go.
package codemode

import (
	"sync/atomic"

	"modernc.org/quickjs"
)

// The single entry never contains model code, tool schemas, VM values or credentials.
// A cancelled or failed compile cannot poison later executions.
var bridgeCode atomic.Pointer[[]byte]

func bridgeFactory(vm *quickjs.VM) (quickjs.Value, error) {
	code := bridgeCode.Load()
	if code == nil {
		compiled, err := vm.Compile(bridgeSource, quickjs.EvalGlobal)
		if err != nil {
			return quickjs.Value{}, err
		}
		bridgeCode.CompareAndSwap(nil, &compiled)
		code = bridgeCode.Load()
	}
	return vm.EvalBytecodeValue(*code)
}

const bridgeSource = `((encodedBindings, skills, mcp, limit, pendingLimit, consoleLimit, platform, arch, cwd, agentName) => {
	const call = globalThis.__mecaCall;
	delete globalThis.__mecaCall;
	const lookup = globalThis.__mecaLookup;
	delete globalThis.__mecaLookup;
	const stringify = JSON.stringify, parse = JSON.parse;
	const encodeUTF8 = encodeURIComponent, decodeBytes = unescape;
	const ascii = Function.prototype.call.bind(RegExp.prototype.exec, /^[\x00-\x7f]*$/);
	const ToolError = Error;
	const ToolPromise = Promise;
` + hostSource + pageSource + historySource + `
	const pending = new Map();
	// Only an uncaught rejection of this exact error propagates an existing failure.
	const failures = new WeakSet();
	const rememberFailure = failures.add.bind(failures);
	const tools = Object.create(null);
	const groups = Object.create(null);
	const bindings = parse(encodedBindings);
	for (let i = 0; i < bindings.length; i++) {
		// Each callable must keep its own native index, including grouped overloads.
		const index = i;
		const {Name: name, Path: path, Native: native, Keys: keys, Options: optionsAllowed, Actions: actions, IDField: field, Operation: op, Continue: carry} = bindings[i];
		const send = (args = {}) => {
			const id = call(index, stringify(args));
			const promise = new ToolPromise((resolve, reject) => pending.set(id, {resolve, reject}));
			if (carry) {
				const nextArgs = Object.create(null);
				for (const key of carry) if (args[key] !== undefined) nextArgs[key] = args[key];
				return promise.then(page => withNext(page, cursor => send({...nextArgs,cursor})));
			}
			return promise;
		};
		if (actions) {
			const routes = groups[name] ??= Object.create(null);
			const invoke = input => {
				if (op === "browser_action") return send(input);
				const {action, ...args} = input;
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
					throw new ToolError("Invalid action for tools."+name+". Use catalog.describe('tools."+name+"').");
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
						throw new ToolError("Use tools.shell(command, {stdin?, background?}).");
					delete args.background;
					if (background) args.wait_seconds = 0;
				}
				for (let i = 0; i < keys.length; i++) {
					if (Object.hasOwn(args, keys[i])) throw new ToolError("Duplicate " + keys[i]);
					args[keys[i]] = values[i];
				}
				return send(args);
			};
		} else tools[name] = send;
		Object.defineProperty(tools, path, {value: tools[name]});
	}
` + catalogSource + `
	return { tick, tools: Object.freeze(tools), isToolError: failures.has.bind(failures), serialize(value) {
		const text = stringify(value);
		if (typeof text !== "string") throw new ToolError("unsupported returned JSON value");
		if (text.length > limit) throw new ToolError("return a smaller JSON result");
		if (text.length > limit / 3 && !ascii(text)) {
			// Native codecs count UTF-8 bytes inside the bounded JS heap.
			// JSON.stringify escapes lone surrogates before this conversion.
			if (decodeBytes(encodeUTF8(text)).length > limit) throw new ToolError("return a smaller JSON result");
		}
		return text;
	}, deliver(id, encoded, error) {
		const entry = pending.get(id);
		pending.delete(id);
		const result = parse(encoded);
		if (error) {
			const failure = new ToolError(error);
			failure.output = result;
			rememberFailure(failure);
			entry.reject(failure);
		} else entry.resolve(result);
	}};
})`
