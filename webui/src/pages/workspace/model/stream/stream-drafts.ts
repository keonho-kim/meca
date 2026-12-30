// Purpose: Restore, advance and bound response drafts owned by a task and participant.
// Pattern: Copy on first change in a batch.
// Usage: Snapshot and live projections retain drafts until committed history takes over.
// Related: webui/src/pages/workspace/model/stream/stream-projection.ts, webui/src/pages/workspace/model/stream/history-handoff.ts.
import type { Draft } from '@/pages/workspace/model/types';
import type { EventJson, SnapshotJson } from '@/shared/api';
import { textTail } from '@/shared/lib/utf8';

function draftKey(task: string, agent?: string) {
  return `${task}/${agent ?? ''}`;
}
function emptyDraft(e: EventJson, task: string): Draft {
  return {
    task,
    agent: e.agent ?? '',
    generation: e.generation ?? '0',
    presentation: e.presentation,
    startSequence: e.sequence ?? '0',
    text: '',
    thinking: '',
    truncated: false,
  };
}

const windowChars = 128 * 1024;
const totalChars = 4 * 1024 * 1024;

export function snapshotDrafts(
  snapshot: SnapshotJson,
  revision: number,
  previous?: Record<string, Draft>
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
    values[draftKey(d.taskId, d.agent)] = {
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
  if (previous) {
    const tasks = new Set(
      [...(snapshot.tasks ?? []), ...(snapshot.task ? [snapshot.task] : [])].map((task) => task.id)
    );
    for (const draft of Object.values(previous)) {
      const key = draftKey(draft.task, draft.agent);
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
  }
  boundDrafts(values);
  return values;
}

export function updateDrafts(
  original: Record<string, Draft>,
  drafts: Record<string, Draft>,
  e: EventJson,
  revision: number,
  committed: boolean
) {
  if (!e.taskId) return drafts;
  if (committed) {
    const key = draftKey(e.taskId, e.agent),
      draft = drafts[key];
    if (e.message?.text && e.kind !== 'tool_started') {
      // The committed body can complete or replace a partial streamed reply.
      // Keep a longer live body only when it extends the saved preview.
      const text =
        e.truncated && draft?.text.startsWith(e.message.text) ? draft.text : e.message.text;
      if (drafts === original) drafts = { ...drafts };
      drafts[key] = {
        task: e.taskId,
        agent: e.agent ?? '',
        generation: draft?.generation ?? e.generation ?? '0',
        presentation: e.presentation ?? draft?.presentation,
        startSequence: draft?.startSequence ?? e.sequence ?? '0',
        text: textTail(text, windowChars),
        thinking: draft?.thinking ?? '',
        truncated: !!e.truncated || !!draft?.truncated || text.length > windowChars,
        doneRevision: revision,
        doneThrough: e.historySequence,
      };
    } else if (draft && draft.doneRevision === undefined) {
      if (drafts === original) drafts = { ...drafts };
      drafts[key] = { ...draft, doneRevision: revision, doneThrough: e.historySequence };
    }
  }
  if (e.kind === 'draft_reset') {
    if (drafts === original) drafts = { ...drafts };
    const key = draftKey(e.taskId, e.agent),
      old = drafts[key];
    if (old) {
      if (
        (e.measurement?.attempt ?? 1) <= 1 &&
        (!e.presentation || e.presentation !== old.presentation)
      )
        drafts[`${key}/${old.generation}`] = { ...old, doneRevision: revision };
      delete drafts[key];
    }
    drafts[key] = emptyDraft(e, e.taskId);
  } else if (e.kind === 'request_finished') {
    for (const [key, draft] of Object.entries(drafts)) {
      if (draft.task !== e.taskId) continue;
      if (drafts === original) drafts = { ...drafts };
      drafts[key] = { ...draft, doneRevision: revision, doneThrough: e.historyThrough };
    }
  } else if (e.kind === 'assistant_delta' && e.message) {
    if (drafts === original) drafts = { ...drafts };
    const key = draftKey(e.taskId, e.agent),
      generation = e.generation ?? '0';
    const old = drafts[key];
    const value = old && old.generation === generation && !e.reset ? old : emptyDraft(e, e.taskId);
    const text = value.text + (e.message.text ?? ''),
      thinking = value.thinking + (e.message.thinking ?? '');
    drafts[key] = {
      ...value,
      text: textTail(text, windowChars),
      thinking: textTail(thinking, windowChars),
      truncated: value.truncated || text.length > windowChars || thinking.length > windowChars,
    };
  }
  return drafts;
}

export function boundDrafts(drafts: Record<string, Draft>) {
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
