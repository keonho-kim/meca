// Purpose: Preserve the committed event receipt used to gate transport-side effects.
// Pattern: Store boundary regressions for replay, no-op and reentrant delivery.
// Usage: Bun runs this with the workspace model tests.
// Related: webui/src/pages/workspace/model/stream/stream-slice.ts, webui/src/pages/workspace/api/events.ts.
import { afterEach, beforeEach, expect, test } from 'bun:test';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import type { EventJson } from '@/shared/api';

const target = { workspace: 'w', session: 's' };
const identity = { workspaceId: 'w', sessionId: 's', taskId: 't' };
beforeEach(() => {
  useWorkspaceStore.setState(
    { ...useWorkspaceStore.getInitialState(), selection: target, replayCursor: 'epoch:1' },
    true
  );
});
afterEach(() => useWorkspaceStore.setState(useWorkspaceStore.getInitialState(), true));

test('receive returns original accepted controls after committing the same batch', () => {
  const start = { ...identity, kind: 'request_started', cursor: 'epoch:2', status: 'running' };
  const usage = {
    ...identity,
    kind: 'usage',
    cursor: 'epoch:3',
    usage: { input: '1', output: '2' },
  };
  const stale = { ...identity, kind: 'usage', cursor: 'epoch:2' };
  const accepted = useWorkspaceStore
    .getState()
    .receive([start, start, usage, stale, { ...stale, cursor: 'old:99' }]);
  expect(accepted).toEqual([start, usage]);
  expect(useWorkspaceStore.getState().replayCursor).toBe('epoch:3');
});

test('rejected batches preserve the complete snapshot and cursor', () => {
  const activity = Array.from({ length: 130 }, () => ({ kind: 'progress' }));
  useWorkspaceStore.setState({ events: activity });
  expect(
    useWorkspaceStore.getState().receive([
      { ...identity, kind: 'request_finished', cursor: 'epoch:1' },
      { ...identity, kind: 'request_finished', cursor: 'old:50' },
    ])
  ).toEqual([]);
  expect(useWorkspaceStore.getState().events).toEqual(activity);
  expect(useWorkspaceStore.getState().replayCursor).toBe('epoch:1');
});

test('receipts include accepted remote and cursorless controls even without selected content', () => {
  const remote = {
    kind: 'session_opened',
    workspaceId: 'other',
    sessionId: 'remote',
    cursor: 'epoch:2',
  };
  const local = { ...identity, kind: 'request_started', status: 'running' };
  const batch = [remote, local];
  const previous = useWorkspaceStore.getState();
  expect(previous.receive(batch)).toEqual(batch);
  expect(useWorkspaceStore.getState().replayCursor).toBe('epoch:2');
  expect(useWorkspaceStore.getState().tasks.t?.status).toBe('running');
  expect(useWorkspaceStore.getState().events).toEqual(previous.events);
});

test('a subscriber delivering another batch cannot replace the original receipt', () => {
  const first = { ...identity, kind: 'request_started', status: 'running', cursor: 'epoch:2' };
  const final = { ...identity, kind: 'request_finished', status: 'answered', cursor: 'epoch:3' };
  let nested: readonly EventJson[] | undefined;
  const stop = useWorkspaceStore.subscribe((state) => {
    if (state.replayCursor === 'epoch:2') nested = state.receive([final]);
  });
  try {
    expect(useWorkspaceStore.getState().receive([first])).toEqual([first]);
    expect(nested).toEqual([final]);
    expect(useWorkspaceStore.getState().tasks.t?.status).toBe('answered');
    expect(useWorkspaceStore.getState().replayCursor).toBe('epoch:3');
  } finally {
    stop();
  }
});
