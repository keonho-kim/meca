// Purpose: Drive browser observer delivery and deadlines without real sockets or credentials.
// Pattern: Deterministic WebSocket, authentication and owned-clock fixtures.
// Usage: Native stream and workspace observer tests install and restore these adapters.
// Related: webui/src/pages/workspace/api/observer.ts.
import { fromJson, toBinary } from '@bufbuild/protobuf';
import { setRequestAccess } from '@/shared/api/access-lifetime';
import { ObserverBatchSchema } from '@/shared/api/gen/meca/v1/state_pb';
export class TestSocket {
  static OPEN = 1;
  static ready: (socket: TestSocket) => void = () => {};
  static all: TestSocket[] = [];
  readyState = 1;
  closed = false;
  id = '';
  onopen: (() => void) | null = null;
  onclose: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onmessage: ((event: MessageEvent<unknown>) => void) | null = null;
  sent: { id: string; url?: string }[] = [];
  constructor() {
    TestSocket.all.push(this);
    queueMicrotask(() => this.onopen?.());
  }
  send(body: string) {
    const frame = JSON.parse(body) as { id: string; url?: string };
    this.sent.push(frame);
    if (frame.url) {
      this.id = frame.id;
      TestSocket.ready(this);
    }
  }
  close() {
    this.closed = true;
    this.readyState = 3;
    this.onclose?.();
  }
  dispatchEvent(event: MessageEvent<string>) {
    this.onmessage?.(
      new MessageEvent('message', {
        data: toBinary(
          ObserverBatchSchema,
          fromJson(ObserverBatchSchema, {
            id: this.id,
            messages: [JSON.parse(event.data)],
          })
        ).buffer,
      })
    );
    return true;
  }
}
export function streamFetch(
  fetcher: (url: string | URL | Request, options?: RequestInit) => Promise<Response>
) {
  setRequestAccess(true);
  return Object.assign(
    (url: string | URL | Request, options?: RequestInit) =>
      String(url) === '/v1/ui/session'
        ? Promise.resolve(Response.json({ authenticated: true }))
        : fetcher(url, options),
    { preconnect: globalThis.fetch.preconnect }
  );
}
export const settleStream = async () => {
  for (let i = 0; i < 24; i++) await Promise.resolve();
};

export function streamClock() {
  const original = { set: globalThis.setTimeout, clear: globalThis.clearTimeout };
  const pending = new Map<number, { at: number; run: () => void }>();
  let now = 0;
  let sequence = 0;
  globalThis.setTimeout = ((run: () => void, delay = 0) => {
    pending.set(++sequence, { at: now + delay, run });
    return sequence;
  }) as unknown as typeof setTimeout;
  globalThis.clearTimeout = ((id: number) => pending.delete(id)) as unknown as typeof clearTimeout;
  const nextTimer = () => [...pending.entries()].sort((left, right) => left[1].at - right[1].at)[0];
  const advance = async (elapsed: number) => {
    const through = now + elapsed;
    for (;;) {
      const entry = nextTimer();
      if (!entry || entry[1].at > through) break;
      pending.delete(entry[0]);
      now = entry[1].at;
      entry[1].run();
      await settleStream();
    }
    now = through;
  };
  return {
    pending,
    advance,
    next: async () => {
      const entry = nextTimer();
      if (!entry) throw new Error('missing stream timer');
      await advance(entry[1].at - now);
    },
    restore: () => {
      pending.clear();
      globalThis.setTimeout = original.set;
      globalThis.clearTimeout = original.clear;
    },
  };
}
