// Purpose: Admit replay frames once and project bounded drafts, history handoffs and task indicators.
// Pattern: Pure presentation reducer.
// Usage: Zustand commits the projection and returns its accepted frames to gate transport effects.
// Related: webui/src/pages/workspace/model/store.ts, webui/src/pages/workspace/api/events.ts.

import { isHistoryBoundary } from '@/pages/workspace/model/chat-events';
import { compactDeltas } from '@/pages/workspace/model/delta-batch';
import { orderedEvents } from '@/pages/workspace/model/history-handoff';
import { presentationGroup } from '@/pages/workspace/model/presentation-order';
import { trimTasks } from '@/pages/workspace/model/task-state';
import type { Draft, WorkspaceState } from '@/pages/workspace/model/types';
import type { EventJson, SnapshotJson } from '@/shared/api';
import { textTail } from '@/shared/lib/utf8';

const windowChars = 128 * 1024;
const totalChars = 4 * 1024 * 1024;

export function snapshotDrafts(
  snapshot: SnapshotJson,
  revision: number,
  previous: Record<string, Draft> = {}
) {
  const values: Record<string, Draft> = {};
  for (const d of snapshot.drafts ?? []) {
    if (!d.taskId) continue;
    const saved =
      d.committed && d.presentation && !d.text
        ? snapshot.activity?.find(
            (event) =>
              event.taskId === d.taskId &&
              (event.agent ?? '') === (d.agent ?? '') &&
              event.presentation === d.presentation &&
              event.historySequence === d.historySequence &&
              ['progress', 'team_progress'].includes(event.kind ?? '')
          )
        : undefined;
    values[`${d.taskId}/${d.agent ?? ''}`] = {
      task: d.taskId,
      agent: d.agent ?? '',
      generation: d.generation ?? '0',
      presentation: d.presentation,
      startSequence: d.startSequence ?? '0',
      text: d.text || saved?.message?.text || '',
      thinking: d.thinking ?? '',
      truncated: !!d.truncated,
      ...(d.committed ? { doneRevision: revision, doneThrough: d.historySequence } : {}),
    };
  }
  const tasks = new Set(
    [...(snapshot.tasks ?? []), ...(snapshot.task ? [snapshot.task] : [])].map((task) => task.id)
  );
  for (const draft of Object.values(previous)) {
    const key = `${draft.task}/${draft.agent}`;
    const current = values[key];
    if (
      !draft.presentation ||
      !tasks.has(draft.task) ||
      current?.presentation === draft.presentation
    )
      continue;
    if (draft.doneRevision === undefined && !current?.presentation) continue;
    values[`${key}/${draft.generation}`] = { ...draft, doneRevision: revision };
  }
  boundDrafts(values);
  return values;
}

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
    if (e.kind === 'request_started' || e.kind === 'request_finished') {
      if (tasks === state.tasks) tasks = { ...tasks };
      tasks[e.taskId] = {
        ...(e.kind === 'request_started' &&
          tasks[e.taskId]?.directions && { directions: tasks[e.taskId]?.directions }),
        id: e.taskId,
        workspace: e.workspaceId ?? '',
        session: e.sessionId ?? '',
        status: e.status ?? 'running',
        historyThrough: e.historyThrough,
      };
    }
    let task = tasks[e.taskId];
    if (task?.directions?.length && e.kind === 'user_message') {
      if (tasks === state.tasks) tasks = { ...tasks };
      task = { ...task, directions: task.directions.slice(1) };
      tasks[e.taskId] = task;
    }
    if (e.presentation && task && !task.presentationGroup) {
      if (tasks === state.tasks) tasks = { ...tasks };
      tasks[e.taskId] = {
        ...task,
        presentationGroup: presentationGroup(e.presentation),
      };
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
    if (isHistoryBoundary(e)) {
      historyRevision++;
      const key = `${e.taskId}/${e.agent ?? ''}`,
        draft = drafts[key];
      if (e.message?.text && e.kind !== 'tool_started') {
        // The committed body can complete or replace a partial streamed reply.
        // Keep a longer live body only when it extends the saved preview.
        const text =
          e.truncated && draft?.text.startsWith(e.message.text) ? draft.text : e.message.text;
        if (drafts === state.drafts) drafts = { ...drafts };
        drafts[key] = {
          task: e.taskId,
          agent: e.agent ?? '',
          generation: draft?.generation ?? e.generation ?? '0',
          presentation: e.presentation ?? draft?.presentation,
          startSequence: draft?.startSequence ?? e.sequence ?? '0',
          text: textTail(text, windowChars),
          thinking: draft?.thinking ?? '',
          truncated: !!e.truncated || !!draft?.truncated || text.length > windowChars,
          doneRevision: historyRevision,
          doneThrough: e.historySequence,
        };
      } else if (draft && draft.doneRevision === undefined) {
        if (drafts === state.drafts) drafts = { ...drafts };
        drafts[key] = { ...draft, doneRevision: historyRevision, doneThrough: e.historySequence };
      }
    }
    if (e.kind === 'draft_reset') {
      historyRevision++;
      if (drafts === state.drafts) drafts = { ...drafts };
      const key = `${e.taskId}/${e.agent ?? ''}`,
        old = drafts[key];
      if (old) {
        if (
          (e.measurement?.attempt ?? 1) <= 1 &&
          (!e.presentation || e.presentation !== old.presentation)
        )
          drafts[`${key}/${old.generation}`] = { ...old, doneRevision: historyRevision };
        delete drafts[key];
      }
      drafts[key] = {
        task: e.taskId,
        agent: e.agent ?? '',
        generation: e.generation ?? '0',
        presentation: e.presentation,
        startSequence: e.sequence ?? '0',
        text: '',
        thinking: '',
        truncated: false,
      };
    } else if (e.kind === 'request_finished') {
      historyRevision++;
      const finished = tasks[e.taskId];
      if (finished) tasks[e.taskId] = { ...finished, doneRevision: historyRevision };
      if (drafts === state.drafts) drafts = { ...drafts };
      for (const [key, draft] of Object.entries(drafts))
        if (draft.task === e.taskId)
          drafts[key] = { ...draft, doneRevision: historyRevision, doneThrough: e.historyThrough };
    } else if (e.kind === 'assistant_delta' && e.message) {
      if (drafts === state.drafts) drafts = { ...drafts };
      const key = `${e.taskId}/${e.agent ?? ''}`,
        generation = e.generation ?? '0';
      const old = drafts[key];
      const value =
        old && old.generation === generation && !e.reset
          ? old
          : {
              task: e.taskId,
              agent: e.agent ?? '',
              generation,
              presentation: e.presentation,
              startSequence: e.sequence ?? '0',
              text: '',
              thinking: '',
              truncated: false,
            };
      const text = value.text + (e.message.text ?? ''),
        thinking = value.thinking + (e.message.thinking ?? '');
      drafts[key] = {
        ...value,
        text: textTail(text, windowChars),
        thinking: textTail(thinking, windowChars),
        truncated: value.truncated || text.length > windowChars || thinking.length > windowChars,
      };
    } else if (
      e.tool ||
      e.work ||
      e.notice ||
      (e.message && !['progress', 'team_progress', 'thinking'].includes(e.kind ?? ''))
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

function boundDrafts(drafts: Record<string, Draft>) {
  const keys = Object.keys(drafts);
  let count = 0,
    chars = 0;
  for (const [index, key] of keys.entries()) {
    const draft = drafts[key];
    if (!draft) continue;
    if (index < keys.length - 128 && draft.doneRevision !== undefined) {
      delete drafts[key];
      continue;
    }
    count++;
    chars += draft.text.length + draft.thinking.length;
  }
  if (chars <= totalChars) return;
  const limit = Math.floor(totalChars / (count * 2));
  for (const [key, d] of Object.entries(drafts)) {
    drafts[key] = {
      ...d,
      text: textTail(d.text, limit),
      thinking: textTail(d.thinking, limit),
      truncated: true,
    };
  }
}
