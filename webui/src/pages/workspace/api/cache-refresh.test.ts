// Purpose: Verify event bursts cause one refresh and disposal releases deferred query references.
// Pattern: Query observer contract with an explicitly controlled clock boundary.
// Usage: bun test src/pages/workspace/api/cache-refresh.test.ts.
// Related: webui/src/pages/workspace/api/cache-refresh.ts.
import { expect, test } from 'bun:test';
import { QueryObserver } from '@tanstack/react-query';
import { invalidate, observeQueryRefresh } from '@/pages/workspace/api/cache-refresh';
import { queries } from '@/shared/api';

function observeReads(load: () => Promise<number>) {
  const queryKey = ['sessions', 'refresh'];
  const observer = new QueryObserver(queries, {
    queryKey,
    initialData: 0,
    staleTime: Infinity,
    gcTime: Infinity,
    queryFn: load,
  });
  const unsubscribe = observer.subscribe(() => {});
  let scheduled = 0;
  let pending: (() => void) | undefined;
  const stop = observeQueryRefresh((run) => {
    scheduled++;
    pending = run;
    return () => {
      pending = undefined;
    };
  });
  return {
    observer,
    invalidate: () => invalidate(queryKey),
    settle: () => queries.refetchQueries({ queryKey, exact: true }, { cancelRefetch: false }),
    get scheduled() {
      return scheduled;
    },
    tick() {
      const run = pending;
      pending = undefined;
      run?.();
      return !!run;
    },
    close() {
      stop();
      unsubscribe();
      observer.destroy();
      queries.removeQueries({ queryKey, exact: true });
    },
  };
}

test('invalidation bursts coalesce and disposal cancels the pending refresh', async () => {
  let reads = 0;
  const clock = observeReads(async () => ++reads);
  try {
    clock.invalidate();
    clock.invalidate();
    expect(clock.scheduled).toBe(1);
    expect(reads).toBe(0);
    expect(clock.tick()).toBe(true);
    await clock.settle();
    expect(reads).toBe(1);
    clock.invalidate();
    expect(clock.scheduled).toBe(2);
  } finally {
    clock.close();
  }
  expect(clock.tick()).toBe(false);
});

for (const timing of ['before tick', 'during refresh'] as const) {
  test(`invalidation during a read survives the stale reply ${timing}`, async () => {
    const held = Promise.withResolvers<number>();
    let reads = 0;
    const clock = observeReads(() => (++reads === 1 ? held.promise : Promise.resolve(2)));
    try {
      const first = clock.observer.refetch();
      clock.invalidate();
      if (timing === 'during refresh') {
        clock.tick();
        clock.invalidate();
        clock.invalidate();
      }
      expect(reads).toBe(1);
      expect(clock.scheduled).toBe(1);
      held.resolve(1);
      await first;
      expect(clock.scheduled).toBe(timing === 'during refresh' ? 2 : 1);
      expect(clock.tick()).toBe(true);
      expect(reads).toBe(2);
      await clock.settle();
      expect(clock.observer.getCurrentResult().data).toBe(2);
    } finally {
      clock.close();
    }
  });
}
