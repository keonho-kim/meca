// Purpose: Provide script-local output, process information and cancellable timers.
// Pattern: workerd host bindings owned by one program's event loop.
// Usage: The worker installs these capabilities alongside the tool bridge.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/compile.go.
package codemode

const hostTypes = `declare class TextEncoder { encode(text?:string):Uint8Array }
declare class TextDecoder { constructor(label?:string, options?:{fatal?:boolean;ignoreBOM?:boolean}); decode(data?:ArrayBuffer|ArrayBufferView,options?:{stream?:boolean}):string }
declare const console: Readonly<Record<"log"|"info"|"warn"|"error", (...values: unknown[]) => void>>;
declare function setTimeout(callback: (...args: any[]) => void, ms?: number, ...args: any[]): number;
declare function clearTimeout(id?: number): void;
declare const process: {
  readonly platform: string;
  readonly arch: string;
  readonly env: Record<string, string | undefined>;
  cwd(): string;
  nextTick<A extends unknown[]>(fn: (...args: A) => void, ...args: A): void;
  readonly stdout: {write(text: string): boolean};
  readonly stderr: {write(text: string): boolean};
};
`

const hostSource = `

 const format = value => {
  if (typeof value === "string") return value;
  try { return stringify(value) ?? String(value); } catch { return String(value); }
 };
 let writable = true;
 // Keep oversized messages inside the VM except for bounded preview windows.
 const slice=Function.prototype.call.bind(String.prototype.slice);
 const emit=(err,text)=>writable=text.length>consoleLimit
  ? write(err,slice(text,0,consoleLimit/2),slice(text,-consoleLimit/2))
  : write(err,text);
 const log = err => (...values) => {
  if (!writable) return;
  const parts = values.map(format), text = parts.join(" ") + "\n";
  // Keep large stdout arguments intact for matching, without changing the stream.
  if (err || text.length > consoleLimit || text.length * 3 < o.Preview) {
   emit(err, text);
   return;
  }
  let start = 0, pos = 0;
  for (const part of parts) {
   if (part.length * 3 >= o.Preview) {
    if (start < pos && !emit(false, slice(text,start,pos))) return;
    if (!emit(false, part)) return;
    start = pos + part.length;
   }
   pos += part.length + 1;
  }
  emit(false, slice(text,start));
 };
 const stream = err => Object.freeze({write: text => writable && emit(err, String(text))});
 const timers = new Map(), now = Date.now;
 const {max, min, trunc} = Math;
 let sequence = 0;
 function schedule(callback, ms = 0, ...args) {
  if (typeof callback !== "function") throw new TypeError("Expected a callback");
  if (timers.size >= pendingLimit) throw new RangeError("Too many pending timers");
  const id = ++sequence;
  const when = now() + max(0, trunc(Number(ms)) || 0);
  timers.set(id, {id, when, run: () => callback(...args)});
  return id;
 }
 function tick() {
  let next;
  for (const timer of timers.values()) {
   if (!next || timer.when < next.when) next = timer;
  }
  if (!next) return -1;
  const delay = next.when - now();
  if (delay > 0) return min(delay, 2147483647);
  timers.delete(next.id);
  next.run();
  return 0;
 }
 Object.defineProperties(globalThis, {
  fetch:{value:undefined}, WebSocket:{value:undefined}, WebSocketPair:{value:undefined},
  console: {value: Object.freeze({log: log(false), info: log(false), warn: log(true), error: log(true)})},
  setTimeout: {value: schedule},
  clearTimeout: {value: id => { timers.delete(id); }},
  process: {value: Object.freeze({
   platform, arch, cwd: () => cwd, env: Object.create(null),
   stdout: stream(false), stderr: stream(true),
   nextTick: (fn, ...args) => { ToolPromise.resolve().then(() => fn(...args)); }
  })}
 });
`
