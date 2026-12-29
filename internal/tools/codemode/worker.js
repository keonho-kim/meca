// Purpose: Drive one checked script over a single private duplex connection.
// Pattern: Exchange batches after the microtask queue drains, one reply at a time.
// Usage: The Go driver owns effects, deadlines, output budgets and shutdown.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/bridge.go.
import execute from "./task.js";

const parse = JSON.parse;
const stringify = JSON.stringify;
const wake = globalThis.setTimeout.bind(globalThis);
const encoder = new TextEncoder();
const bytes = encoder.encode.bind(encoder);

export default {
  fetch(request, env) {
    if (env?.channel && request.headers.get("X-Meca-Channel") !== env.channel)
      return new Response(null, { status: 403 });
    const [client, server] = Object.values(new WebSocketPair());
    server.accept();
    const send = server.send.bind(server);
    const pending = new Map();
    const failures = new WeakSet();
    let api, options, outcome, sequence = 0;
    let calls = [], output = [], available;
    function write(err, text, tail) {
      if (available < 0) return false;
      const length = bytes(text).length;
      if (tail !== undefined || length > available) {
        output.push([err, text, tail ?? text]);
        available = -1;
        return false;
      }
      available -= length;
      if (length) output.push([err, text]);
      return true;
    }
    function invoke(kind, args, index, body, continuation, action) {
      if (pending.size >= options.Pending) throw new RangeError("Too many pending operations");
      const id = ++sequence;
      calls.push({id, kind, args, index, body, continuation, action});
      return new Promise((resolve, reject) => pending.set(id, {resolve, reject}));
    }
    function fail(error) {
      outcome = {done:true, failed:true, rejected:failures.has(error)};
      try {
        outcome.error = String(error).slice(0,16384);
        outcome.kind = String(error?.name ?? "Error").slice(0,64);
        outcome.stack = String(error?.stack ?? "").slice(0,16384);
      } catch {}
    }
    function flush() {
      // Nothing unawaited may start after the function has returned.
      try {
        if (!pending.size) {
          const delay = api.tick();
          if (delay >= 0) { wake(flush, delay); return; }
        }
        if (!outcome && !pending.size) outcome = {done:true,unresolved:true};
        if (outcome && pending.size && !outcome.failed) outcome = {done:true,unawaited:true};
        send(stringify({ ...outcome, calls:outcome ? [] : calls, output }));
        calls = [];
        output = [];
      } catch (error) {
        fail(error);
        send(stringify(outcome));
      }
    }
    server.addEventListener("message", event => {
      try {
        const input = parse(event.data);
        if (!api) {
          options = input;
          available = options.Console;
          api = install(options,invoke,write);
          execute(api.tools).then(value => {
            const encoded = value === undefined ? undefined : api.serialize(value);
            outcome = {done:true, value:encoded};
          }).catch(fail);
        } else {
          for (const reply of input) {
            const entry = pending.get(reply.id);
            pending.delete(reply.id);
            if (reply.error) {
              const error = new Error(reply.error);
              error.output = reply.value;
              if (reply.tool) failures.add(error);
              entry.reject(error);
            } else entry.resolve(reply.value);
          }
        }
      } catch (error) {
        fail(error);
      }
      wake(flush,0);
    });
    return new Response(null,{status:101,webSocket:client});
  }
};
