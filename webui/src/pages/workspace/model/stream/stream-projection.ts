// Purpose: Admit replay frames once and project bounded drafts, history handoffs and task indicators.
// Pattern: Pure presentation reducer.
// Usage: Zustand commits the projection and returns its accepted frames to gate transport effects.
// Related: webui/src/pages/workspace/model/store.ts, webui/src/pages/workspace/api/events.ts.

import { compactDeltas } from '@/pages/workspace/model/stream/delta-batch';
import { orderedEvents } from '@/pages/workspace/model/stream/history-handoff';
import { boundDrafts, updateDrafts } from '@/pages/workspace/model/stream/stream-drafts';
import { trimTasks, updateTask } from '@/pages/workspace/model/stream/task-state';
import { isHistoryBoundary } from '@/pages/workspace/model/timeline/chat-events';
import type { WorkspaceState } from '@/pages/workspace/model/types';
import type { EventJson } from '@/shared/api';

export function applyEvents(
  state: WorkspaceState,
  batch: EventJson[]
): { state: Partial<WorkspaceState>; accepted: readonly EventJson[] } {
  const ordered = orderedEvents(batch, state.replayCursor);
  if (!ordered.events.length) return { state, accepted: ordered.events };
  let { drafts, tasks, events, historyRevision, statistics, completionThrough } = state;
  for (const e of compactDeltas(ordered.events)) {
    if (
      state.removedTarget &&
      state.removedTarget.workspace === e.workspaceId &&
      state.removedTarget.session === e.sessionId
    )
      continue;
    if (!e.taskId || tasks[e.taskId]?.doneRevision !== undefined) continue;
    const task = updateTask(tasks[e.taskId], e);
    if (task && task !== tasks[e.taskId]) {
      if (tasks === state.tasks) tasks = { ...tasks };
      tasks[e.taskId] = task;
    }
    if (e.workspaceId !== state.selection.workspace || e.sessionId !== state.selection.session)
      continue;
    if (e.kind === 'request_started') {
      statistics = null;
      completionThrough = '0';
    }
    if (e.kind === 'request_finished')
      completionThrough = e.errorCode === 'completion_not_saved' ? null : (e.historyThrough ?? '0');
    if (e.statistics || e.completion?.statistics)
      statistics = e.statistics ?? e.completion?.statistics ?? null;
    const committed = isHistoryBoundary(e);
    if (committed || e.kind === 'draft_reset' || e.kind === 'request_finished') historyRevision++;
    if (e.kind === 'request_finished' && task)
      tasks[e.taskId] = { ...task, doneRevision: historyRevision };
    drafts = updateDrafts(state.drafts, drafts, e, historyRevision, committed);
    if (
      e.kind !== 'draft_reset' &&
      e.kind !== 'request_finished' &&
      e.kind !== 'assistant_delta' &&
      (e.tool ||
        e.work ||
        (e.notice && e.kind !== 'compaction_started') ||
        (e.message && !['progress', 'team_progress', 'thinking'].includes(e.kind ?? '')))
    ) {
      if (events === state.events) events = [...events];
      events.push(e);
    }
  }
  if (drafts !== state.drafts) boundDrafts(drafts);
  if (tasks !== state.tasks) trimTasks(tasks);
  if (events.length > 128) events = events.slice(-128);
  if (
    drafts === state.drafts &&
    tasks === state.tasks &&
    events === state.events &&
    historyRevision === state.historyRevision &&
    statistics === state.statistics &&
    completionThrough === state.completionThrough &&
    ordered.cursor === state.replayCursor
  )
    return { state, accepted: ordered.events };
  return {
    state: {
      drafts,
      tasks,
      events,
      historyRevision,
      statistics,
      completionThrough,
      replayCursor: ordered.cursor,
    },
    accepted: ordered.events,
  };
}
