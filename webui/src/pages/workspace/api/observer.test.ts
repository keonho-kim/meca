// Purpose: Verify multiplexed observers recover once and never deliver stale socket frames.
// Pattern: Deterministic browser transport and timer contracts.
// Usage: bun test src/pages/workspace/api/observer.test.ts.
// Related: webui/src/pages/workspace/api/observer.ts, webui/tests/event-stream.ts.
import { afterEach, expect, test } from 'bun:test';
import { settleStream, streamClock, streamFetch, TestSocket } from '#test/event-stream';
import { subscribeEventStream } from '@/pages/workspace/api/observer';

const original = {
  socket: globalThis.WebSocket,
  fetch: globalThis.fetch,
};
let stops: (() => void)[] = [];
let clock: ReturnType<typeof streamClock> | undefined;
afterEach(() => {
  for (const stop of stops) stop();
  stops = [];
  globalThis.WebSocket = original.socket;
  globalThis.fetch = original.fetch;
  clock?.restore();
  clock = undefined;
});
function fixture() {
  TestSocket.all = [];
  TestSocket.ready = () => {};
  globalThis.WebSocket = TestSocket as unknown as typeof WebSocket;
  globalThis.fetch = streamFetch(async () => Response.json({}));
  clock = streamClock();
  return clock;
}
test('task and file observers share one connection and release it after the last owner', async () => {
  const clock = fixture();
  const subscribe = () =>
    subscribeEventStream({
      connect: async () => ({ url: '/events', events: {} }),
      status: () => {},
      failed: () => true,
    });
  stops.push(subscribe(), subscribe());
  await settleStream();
  expect(TestSocket.all).toHaveLength(1);
  expect(TestSocket.all[0]?.sent).toHaveLength(2);
  stops[0]?.();
  expect(TestSocket.all[0]?.closed).toBe(false);
  stops[1]?.();
  expect(TestSocket.all[0]?.closed).toBe(true);
  expect(clock.pending.size).toBe(0);
});
test('a local server remains reachable when the browser reports no internet', async () => {
  fixture();
  const previous = Object.getOwnPropertyDescriptor(navigator, 'onLine');
  Object.defineProperty(navigator, 'onLine', { configurable: true, value: false });
  try {
    stops.push(
      subscribeEventStream({
        connect: async () => ({ url: '/events', events: {} }),
        status: () => {},
        failed: () => true,
      })
    );
    await settleStream();
    expect(TestSocket.all[0]?.sent).toHaveLength(1);
  } finally {
    if (previous) Object.defineProperty(navigator, 'onLine', previous);
    else Reflect.deleteProperty(navigator, 'onLine');
  }
});
test('failed reconnect preparation schedules a fresh attempt', async () => {
  const clock = fixture();
  let attempts = 0;
  stops.push(
    subscribeEventStream({
      connect: async () => {
        if (++attempts === 2) throw new Error('temporary failure');
        return { url: '/events', events: {} };
      },
      status: () => {},
      failed: () => true,
    })
  );
  await settleStream();
  TestSocket.all[0]?.onerror?.();
  expect(TestSocket.all[0]?.closed).toBe(true);
  await clock.next();
  expect(attempts).toBe(2);
  expect(clock.pending.size).toBe(1);
  await clock.next();
  expect(attempts).toBe(3);
});
test('malformed frames reconnect and a closed source cannot deliver another event', async () => {
  const clock = fixture();
  let delivered = 0;
  stops.push(
    subscribeEventStream({
      connect: async () => ({ url: '/events', events: { event: () => delivered++ } }),
      status: () => {},
      failed: () => true,
    })
  );
  await settleStream();
  const old = TestSocket.all[0];
  if (!old) throw new Error('stream socket did not open');
  old.onmessage?.(new MessageEvent('message', { data: '{' }));
  await clock.next();
  old.dispatchEvent(new MessageEvent('event', { data: '{"event":{"kind":"assistant_delta"}}' }));
  TestSocket.all[1]?.dispatchEvent(
    new MessageEvent('event', { data: '{"event":{"kind":"assistant_delta"}}' })
  );
  expect(delivered).toBe(1);
});
