// Purpose: Run each captured follow-up as a separate task after a confirmed successful predecessor.
// Pattern: Deduplicated per-conversation completion queue.
// Usage: Stream terminal events and queue editing/resume controls call this owner.
// Related: webui/src/pages/workspace/model/composer/submission.ts, webui/src/pages/workspace/ui/composer/queue.tsx.

import { reportError } from '@/entities/server-session';
import {
  awaitSubmission,
  pendingSubmission,
  reconcile,
  startRequest,
} from '@/pages/workspace/model/composer/submission';
import { type Target, targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';

type Completion = { id: string; success: boolean };
const handled = new Set<string>(),
  queued = new Set<string>(),
  editing = new Set<string>();
const completions = new Map<string, { events: Completion[]; running: boolean }>();

export function completed(target: Target, id: string, outcome: string, errorCode: string) {
  const state = useWorkspaceStore.getState(),
    key = targetKey(target);
  if (state.pausedQueues[key] || (!state.queues[key]?.length && !pendingSubmission(target))) return;
  if (handled.has(id) || queued.has(id)) return;
  queued.add(id);
  let queue = completions.get(key);
  if (!queue) {
    queue = { events: [], running: false };
    completions.set(key, queue);
  }
  queue.events.push({ id, success: outcome === 'completed' && !errorCode });
  void drain(target);
}
async function drain(target: Target) {
  const key = targetKey(target);
  const queue = completions.get(key);
  if (!queue || queue.running || editing.has(key) || useWorkspaceStore.getState().pausedQueues[key])
    return;
  queue.running = true;
  try {
    const list = queue.events;
    while (list.length) {
      const event = list[0];
      if (!event) break;
      await awaitSubmission(target);
      if (completions.get(key) !== queue) return;
      await reconcile(target, event.id);
      if (
        completions.get(key) !== queue ||
        editing.has(key) ||
        pendingSubmission(target) ||
        useWorkspaceStore.getState().pausedQueues[key]
      )
        return;
      list.shift();
      queued.delete(event.id);
      handled.add(event.id);
      if (handled.size > 2048) {
        const oldest = handled.values().next();
        if (!oldest.done) handled.delete(oldest.value);
      }
      const state = useWorkspaceStore.getState();
      if (!event.success && state.queues[key]?.length) {
        state.set({ pausedQueues: { ...state.pausedQueues, [key]: true } });
        return;
      }
      const next = state.queues[key]?.[0];
      if (next) await startRequest(target, next);
    }
    if (completions.get(key) === queue) completions.delete(key);
  } catch (error) {
    if (completions.get(key) !== queue) return;
    const state = useWorkspaceStore.getState();
    state.set({ pausedQueues: { ...state.pausedQueues, [key]: true } });
    reportError(error);
  } finally {
    queue.running = false;
  }
}
export function queueEditing(target: Target, value: boolean) {
  const key = targetKey(target);
  if (value) editing.add(key);
  else {
    editing.delete(key);
    void drain(target);
  }
}
export async function resumeQueue(target: Target) {
  if (
    Object.values(useWorkspaceStore.getState().tasks).some(
      (t) =>
        t.workspace === target.workspace &&
        t.session === target.session &&
        ['running', 'accepted', 'canceling'].includes(t.status)
    )
  )
    return;
  const key = targetKey(target),
    state = useWorkspaceStore.getState();
  const pausedQueues = { ...state.pausedQueues };
  delete pausedQueues[key];
  state.set({ pausedQueues });
  if (completions.get(key)?.events.length) {
    await drain(target);
    return;
  }
  const next = state.queues[key]?.[0];
  if (next) {
    try {
      if (!(await startRequest(target, next)))
        useWorkspaceStore
          .getState()
          .set({ pausedQueues: { ...useWorkspaceStore.getState().pausedQueues, [key]: true } });
    } catch (error) {
      useWorkspaceStore
        .getState()
        .set({ pausedQueues: { ...useWorkspaceStore.getState().pausedQueues, [key]: true } });
      reportError(error);
    }
  }
}
export function clearFollowupsTarget(target: Target) {
  const key = targetKey(target);
  for (const event of completions.get(key)?.events ?? []) queued.delete(event.id);
  completions.delete(key);
  editing.delete(key);
}
