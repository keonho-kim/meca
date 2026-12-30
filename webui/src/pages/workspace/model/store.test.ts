// Purpose: Verify input revisions, workspace task selection and bounded conversation history.
// Pattern: Deterministic workspace state boundary tests.
// Usage: bun test src exercises workspace subscriptions without rendering UI.
// Related: webui/src/pages/workspace/model/store.ts, webui/src/pages/workspace/api/cache-policy.ts.
import { afterEach, beforeEach, expect, test } from 'bun:test';
import { observeConversationCache } from '@/pages/workspace/api/cache-policy';
import { inputBytes } from '@/pages/workspace/model/composer/input-usage';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { activeTask } from '@/pages/workspace/model/stream/task-state';
import { queries } from '@/shared/api';

beforeEach(() => {
  queries.clear();
  useWorkspaceStore.setState(useWorkspaceStore.getInitialState(), true);
});
afterEach(() => queries.clear());
const target = { workspace: 'alpha', session: 'one' };

function currentInput() {
  const input = useWorkspaceStore.getState().inputs['alpha/one'];
  if (!input) throw new Error('Expected the captured input fixture');
  return input;
}

test('native edit accounting rejects stale revisions and preserves exact Unicode bytes', () => {
  const state = useWorkspaceStore.getState();
  state.patchInput(target, { text: 'x'.repeat(80000) });
  const previous = currentInput();
  state.patchInput(
    target,
    { text: `${previous.text.slice(0, 40000)}한${previous.text.slice(40001)}` },
    { start: 40000, end: 40001, inserted: '한', revision: previous.revision }
  );
  const changed = currentInput();
  expect(inputBytes(changed)).toBe(80002);
  state.patchInput(
    target,
    { text: '😀' },
    { start: 0, end: 80000, inserted: '😀', revision: previous.revision }
  );
  expect(inputBytes(currentInput())).toBe(4);
});

test('an unchanged input preserves the pending request revision', () => {
  const state = useWorkspaceStore.getState();
  state.patchInput(target, { text: 'original' });
  const revision = currentInput().revision;
  state.patchInput(target, { text: 'original', paths: [], files: [] });
  expect(currentInput().revision).toBe(revision);
});

test('another workspace task does not replace the selected active task', () => {
  const selected = { id: 'one', ...target, status: 'running' };
  useWorkspaceStore.setState({
    tasks: {
      one: selected,
      two: { id: 'two', workspace: 'beta', session: 'two', status: 'running' },
    },
  });
  expect(activeTask(target, useWorkspaceStore.getState().tasks)).toEqual(selected);
});

test('conversation cache retention is bounded only while its page owns the observer', () => {
  const stop = observeConversationCache();
  for (let i = 0; i < 20; i++) queries.setQueryData(['history', 'alpha', String(i)], { body: i });
  const retained = queries.getQueryCache().getAll().length;
  stop();
  expect(queries.getQueryData(['history', 'alpha', '0'])).toBeUndefined();
  expect(queries.getQueryData(['history', 'alpha', '19'])).toEqual({ body: 19 });
  queries.setQueryData(['history', 'alpha', 'after-dispose'], { body: 21 });
  expect(queries.getQueryCache().getAll()).toHaveLength(retained + 1);
});

test('clearing an input releases empty metadata without reusing its request revision', () => {
  const state = useWorkspaceStore.getState();
  state.patchInput(target, { text: 'first' });
  const revision = useWorkspaceStore.getState().inputs['alpha/one']?.revision ?? 0;
  state.patchInput(target, { text: '' });
  expect(useWorkspaceStore.getState().inputs['alpha/one']).toBeUndefined();
  state.patchInput(target, { text: 'second' });
  expect(useWorkspaceStore.getState().inputs['alpha/one']?.revision).toBeGreaterThan(revision);
});

test('input accounting follows external resets and frees removed draft bytes', () => {
  const state = useWorkspaceStore.getState();
  expect(state.patchInput(target, { text: 'x'.repeat(32 * 1024 * 1024) })).toBe(true);
  expect(state.patchInput({ workspace: 'alpha', session: 'two' }, { text: 'x' })).toBe(false);
  useWorkspaceStore.setState({ inputs: {} });
  expect(state.patchInput(target, { text: 'replacement' })).toBe(true);
});

test('inactive cache byte limits evict one oversized body without waiting for the count limit', () => {
  const stop = observeConversationCache();
  try {
    queries.setQueryData(['history', 'alpha', 'large'], { text: 'x'.repeat(9 * 1024 * 1024) });
    expect(queries.getQueryData(['history', 'alpha', 'large'])).toBeUndefined();
  } finally {
    stop();
  }
});

test('an image-bearing queued request remains valid when its text is cleared', async () => {
  const state = useWorkspaceStore.getState();
  const image = new File(['pixels'], 'draft.png', { type: 'image/png' });
  state.patchInput(target, { text: 'Optional caption', files: [image] });
  state.enqueue(target, currentInput());
  const item = useWorkspaceStore.getState().queues['alpha/one']?.[0];
  if (!item) throw new Error('Expected the queued image fixture');
  expect(state.updateQueue(target, item.id, '')).toBe(true);
  const file = useWorkspaceStore.getState().queues['alpha/one']?.[0]?.files[0];
  expect(await file?.text()).toBe('pixels');
});
