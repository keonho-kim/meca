// Purpose: Provide script-local output, process information and cancellable timers.
// Pattern: QuickJS host bindings owned by one program's event loop.
// Usage: runtime.install installs these capabilities alongside the tool bridge.
// Related: internal/tools/codemode/engine.go, internal/tools/codemode/compile.go.
package codemode

import (
	"time"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"modernc.org/quickjs"
)

const hostTypes = `declare const console: Readonly<Record<"log"|"info"|"warn"|"error", (...values: unknown[]) => void>>;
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
 const write = globalThis.__mecaOutput;
 delete globalThis.__mecaOutput;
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
  if (writable) emit(err, values.map(format).join(" ") + "\n");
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

// Never run callbacks from another goroutine or while a tool owns delivery.
func (r *runtime) drain(rejected *error) error {
	for {
		wait := -1
		err := r.step(func() error {
			if _, err := r.vm.ExecutePendingJobs(); err != nil {
				return err
			}
			if len(r.active) > 0 || *rejected != nil {
				return nil
			}
			v, err := r.tick.Call(quickjs.UndefinedValue)
			if err != nil {
				return err
			}
			var ok bool
			wait, ok = v.(int)
			if !ok {
				return fault.New(diag.InvalidArgument, diag.CodeInvalidBridge)
			}
			return nil
		})
		if err != nil || wait < 0 {
			return err
		}
		if wait == 0 {
			continue
		}
		delay := time.Duration(wait) * time.Millisecond
		if delay >= r.remaining {
			return fault.New(diag.ResourceExhausted, diag.CodeResourceLimit, "timer delay")
		}
		timer := time.NewTimer(delay)
		select {
		case <-r.ctx.Done():
			timer.Stop()
			return r.ctx.Err()
		case <-timer.C:
			r.remaining -= delay
		}
	}
}
