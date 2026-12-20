// Purpose: Consume private MECA host calls using an injected HTTP transport and app-owned handlers.
// Pattern: Browser-compatible host lifecycle with bounded duplicate identities.
// Usage: Supply fetch or vm.fetch, a server token, registration and normalized handlers.
// Related: api/meca/v1/host.proto, examples/host/mock.ts, docs/host.md.
import { encodeBytes, readHostEvents, type HostCall } from "#host/wire";

class HostHTTPError extends Error {
  constructor(readonly status: number) {
    super(`MECA host HTTP ${status}`);
  }
}
type Connection = { id: string; maxCalls?: number; maxPayloadBytes?: string };
export type Handler = (
  call: HostCall,
  input: unknown,
  signal: AbortSignal,
  emit: (kind: "event" | "done" | "failed", value: unknown) => Promise<void>,
) => Promise<void>;
type Options = {
  baseURL: string;
  token: string;
  fetch: (input: string | URL, init?: RequestInit) => Promise<Response>;
  handlers: Record<string, Handler>;
  release?: (reference: string) => void;
};
const encoder = new TextEncoder();
function delay(signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const aborted = () => {
      clearTimeout(timer);
      reject(signal.reason);
    };
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", aborted);
      resolve();
    }, 100);
    signal.addEventListener("abort", aborted, { once: true });
    if (signal.aborted) aborted();
  });
}

export class HostClient {
  private readonly calls = new Map<
    string,
    { controller: AbortController; promise: Promise<void> }
  >();
  private readonly seen = new Set<string>();
  private readonly preparations = new Map<string, string>();
  private readonly completed: string[] = [];
  private readonly stop = new AbortController();
  private after = "0";
  private registrationKey = crypto.randomUUID();
  constructor(private readonly options: Options) {}

  close() {
    this.stop.abort();
  }

  async register(registration: unknown): Promise<Connection> {
    const { tools, ...identity } = registration as Record<string, unknown>;
    return this.post("/v1/host", {
      manifest: {
        ...identity,
        key: this.registrationKey,
        ...(tools ? { toolsJson: encodeBytes(encoder.encode(JSON.stringify(tools))) } : {}),
      },
    }) as Promise<Connection>;
  }

  async run(connection: Connection, signal?: AbortSignal): Promise<void> {
    const lifetime = AbortSignal.any([this.stop.signal, ...(signal ? [signal] : [])]);
    try {
      while (!lifetime.aborted) {
        try {
          await this.watch(connection, lifetime);
        } catch (error) {
          if (
            lifetime.aborted ||
            (error instanceof HostHTTPError && [400, 401, 403, 404, 409].includes(error.status))
          )
            throw error;
        }
        if (!lifetime.aborted) await delay(lifetime);
      }
    } finally {
      for (const call of this.calls.values()) call.controller.abort();
      await Promise.allSettled([...this.calls.values()].map((call) => call.promise));
      for (const reference of this.preparations.values()) this.options.release?.(reference);
      this.preparations.clear();
    }
  }

  private async post(path: string, body: unknown, signal = this.stop.signal): Promise<unknown> {
    const response = await this.options.fetch(new URL(path, this.options.baseURL), {
      method: "POST",
      headers: {
        Authorization: `Bearer ${this.options.token}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify(body),
      signal,
    });
    if (!response.ok) {
      await response.body?.cancel();
      throw new HostHTTPError(response.status);
    }
    return response.json();
  }

  private async watch(connection: Connection, signal: AbortSignal) {
    const url = new URL("/v1/host/events", this.options.baseURL);
    url.searchParams.set("connection_id", connection.id);
    url.searchParams.set("after", this.after);
    const response = await this.options.fetch(url, {
      headers: { Authorization: `Bearer ${this.options.token}` },
      signal,
    });
    if (!response.ok || !response.body) {
      await response.body?.cancel();
      throw new HostHTTPError(response.status);
    }
    for await (const { call, payload } of readHostEvents(response.body, connection)) {
      this.deliver(call, payload, lifetimeSignal(signal, call.deadline), connection.maxCalls ?? 16);
      this.after = call.cursor;
    }
  }

  private deliver(call: HostCall, payload: Uint8Array, lifetime: AbortSignal, capacity: number) {
    if (call.kind === "cancel") {
      this.calls.get(call.callId)?.controller.abort();
      const ref = this.preparations.get(call.callId);
      if (ref) {
        this.options.release?.(ref);
        this.preparations.delete(call.callId);
      }
      return;
    }
    if (call.kind === "release") {
      this.options.release?.(call.callId);
      for (const [id, ref] of this.preparations)
        if (ref === call.callId) this.preparations.delete(id);
      return;
    }
    if (this.seen.has(call.callId)) return;
    if (this.calls.size >= capacity) throw new Error("Host execution capacity exceeded");
    this.seen.add(call.callId);
    const controller = new AbortController();
    const signal = AbortSignal.any([controller.signal, lifetime]);
    let sequence = 0,
      done = false;
    let queued = Promise.resolve();
    const send = async (kind: "event" | "done" | "failed", value: unknown) => {
      if (done) throw new Error("Host call already completed");
      if (
        kind === "done" &&
        call.kind.endsWith(".prepare") &&
        typeof (value as { Ref?: unknown }).Ref === "string"
      )
        this.preparations.set(call.callId, (value as { Ref: string }).Ref);
      const body = {
        connectionId: call.connectionId,
        callId: call.callId,
        sequence: String(++sequence),
        kind,
        payload: encodeBytes(encoder.encode(JSON.stringify(value))),
      };
      // Retry the same response bytes after a lost acknowledgement, never the handler.
      while (true) {
        try {
          const ack = await this.post(
            `/v1/host/calls/${encodeURIComponent(call.callId)}/events`,
            body,
            lifetime,
          );
          if ((ack as { sequence?: string }).sequence !== body.sequence)
            throw new Error("Host sequence mismatch");
          break;
        } catch (error) {
          if (
            lifetime.aborted ||
            (error instanceof Error && /HTTP (400|401|403|404|409)/.test(error.message))
          )
            throw error;
          await delay(lifetime);
        }
      }
      done = kind !== "event";
    };
    const emit: Parameters<Handler>[3] = (kind, value) => {
      const next = queued.then(() => send(kind, value));
      queued = next;
      return next;
    };
    const promise = Promise.resolve().then(async () => {
      try {
        signal.throwIfAborted();
        const handler = this.options.handlers[call.kind];
        if (!handler) throw new Error("No app handler is registered for this call");
        await handler(
          call,
          JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(payload)),
          signal,
          emit,
        );
        await queued;
        if (!done) throw new Error("App handler did not complete its call");
      } catch {
        if (!done && !lifetime.aborted)
          await emit("failed", {
            Code: "unavailable",
          }).catch(() => {});
      } finally {
        if (signal.aborted && call.kind.endsWith(".prepare")) {
          const ref = this.preparations.get(call.callId);
          if (ref) this.options.release?.(ref);
          this.preparations.delete(call.callId);
        }
        this.calls.delete(call.callId);
        this.completed.push(call.callId);
        if (this.completed.length > 128) this.seen.delete(this.completed.shift()!);
      }
    });
    this.calls.set(call.callId, { controller, promise });
  }
}
function lifetimeSignal(signal: AbortSignal, deadline?: string) {
  if (!deadline) return signal;
  const remaining = Date.parse(deadline) - Date.now();
  if (!Number.isFinite(remaining) || remaining <= 0)
    return AbortSignal.abort(new DOMException("Host deadline exceeded", "TimeoutError"));
  // Beyond a signed 32-bit timer, rely on the engine’s cancellation event.
  if (remaining > 0x7fffffff) return signal;
  return AbortSignal.any([signal, AbortSignal.timeout(remaining)]);
}
