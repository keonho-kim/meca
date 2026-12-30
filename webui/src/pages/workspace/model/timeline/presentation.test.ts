// Purpose: Preserve visibility delivery and ownership with shared presentation observation.
// Pattern: External-store lifecycle contract tests without browser polling.
// Usage: Bun runs this with the workspace model tests.
// Related: webui/src/pages/workspace/model/timeline/presentation.ts, webui/e2e/chat/streaming.spec.ts.
import { afterEach, beforeEach, expect, test } from 'bun:test';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import {
  chatPresentationBlocked,
  observeChatPresentation,
} from '@/pages/workspace/model/timeline/presentation';

const releases: Array<() => void> = [];
beforeEach(() => useWorkspaceStore.setState(useWorkspaceStore.getInitialState(), true));
afterEach(() => {
  for (const release of releases.splice(0)) release();
  useWorkspaceStore.setState(useWorkspaceStore.getInitialState(), true);
});

test('each subscription owns its lifetime even when two consumers use the same callback', () => {
  let calls = 0;
  const notify = () => calls++;
  const first = observeChatPresentation(notify),
    second = observeChatPresentation(notify);
  releases.push(first, second);
  useWorkspaceStore.getState().set({ mode: 'files' });
  expect(calls).toBe(2);
  first();
  first();
  useWorkspaceStore.getState().set({ mode: 'chat' });
  expect(calls).toBe(3);
  second();
  useWorkspaceStore.getState().set({ mode: 'files' });
  expect(calls).toBe(3);
});

test('removing a later subscriber while notifying prevents delivery to the removed owner', () => {
  const calls: string[] = [];
  let releaseLater = () => {};
  releases.push(
    observeChatPresentation(() => {
      calls.push('first');
      releaseLater();
    })
  );
  releaseLater = observeChatPresentation(() => calls.push('removed'));
  releases.push(releaseLater);
  useWorkspaceStore.getState().set({ mode: 'files' });
  expect(calls).toEqual(['first']);
});

test('a new observation reads the current hidden state and publishes only its changes', () => {
  useWorkspaceStore.getState().set({ mode: 'files' });
  let calls = 0;
  releases.push(observeChatPresentation(() => calls++));
  expect(chatPresentationBlocked()).toBe(true);
  useWorkspaceStore.getState().set({ picker: true });
  useWorkspaceStore.getState().set({ mode: 'chat' });
  expect(calls).toBe(0);
  useWorkspaceStore.getState().set({ picker: false });
  expect(calls).toBe(1);
  expect(chatPresentationBlocked()).toBe(false);
});
