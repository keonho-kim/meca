// Purpose: Compare committed transcript positions and discard duplicate or stale replay frames.
// Pattern: Pure ordering decisions independent of transport and React.
// Usage: Stream projection and history acknowledgement share these checks.
// Related: webui/src/pages/workspace/model/stream/stream-projection.ts, webui/src/pages/workspace/model/stream/stream-slice.ts.

import { activeTask, isActiveTask } from '@/pages/workspace/model/stream/task-state';
import { eventIdentities, historyIdentities } from '@/pages/workspace/model/timeline/chat-events';
import type { Target, WorkspaceState } from '@/pages/workspace/model/types';
import type { EventJson, HistoryPageJson } from '@/shared/api';

export function reached(through: string | undefined, required: string | undefined) {
  return !required || required === '0' || BigInt(through ?? '0') >= BigInt(required);
}
export function orderedEvents(batch: EventJson[], previous: string) {
  let cursor = previous,
    filtered: EventJson[] | undefined;
  for (const [index, event] of batch.entries()) {
    const next = event.cursor;
    let accepted = true;
    if (next && cursor) {
      const [epoch, sequence] = next.split(':'),
        [oldEpoch, oldSequence] = cursor.split(':');
      accepted = epoch === oldEpoch && BigInt(sequence ?? '0') > BigInt(oldSequence ?? '0');
    }
    if (!accepted) filtered ??= batch.slice(0, index);
    else {
      if (next) cursor = next;
      filtered?.push(event);
    }
  }
  return { events: filtered ?? batch, cursor };
}

// Release live projections only after durable coverage of their positions.
export function acknowledgeHistory(
  state: WorkspaceState,
  target: Target,
  revision: number,
  page: HistoryPageJson
) {
  if (state.selection.workspace !== target.workspace || state.selection.session !== target.session)
    return;
  let drafts = state.drafts;
  const finished = new Set(
    Object.values(state.tasks)
      .filter(
        (task) =>
          task.workspace === target.workspace &&
          task.session === target.session &&
          !isActiveTask(task.status) &&
          task.doneRevision !== undefined &&
          task.doneRevision <= revision &&
          reached(page.through, task.historyThrough)
      )
      .map((task) => task.id)
  );
  let positions: Map<string, boolean> | undefined;
  for (const [key, draft] of Object.entries(drafts)) {
    if (
      draft.doneRevision === undefined ||
      draft.doneRevision > revision ||
      !reached(page.through, draft.doneThrough)
    )
      continue;
    if (draft.presentation && !finished.has(draft.task)) {
      if (!positions) {
        positions = new Map();
        for (const item of page.items ?? []) {
          const id = item.presentation ?? item.event?.presentation;
          if (id && !positions.get(id))
            positions.set(id, !!(item.message?.text ?? item.event?.message?.text));
        }
      }
      if (draft.text ? !positions.get(draft.presentation) : !positions.has(draft.presentation))
        continue;
    }
    if (drafts === state.drafts) drafts = { ...drafts };
    delete drafts[key];
    const task = state.tasks[draft.task];
    if (task && !isActiveTask(task.status) && reached(page.through, task.historyThrough))
      finished.add(draft.task);
  }
  const represented = new Set<string>();
  if (state.events.length)
    for (const item of page.items ?? [])
      for (const id of historyIdentities(item)) represented.add(id);
  const retained = state.events.filter(
    (event) =>
      !finished.has(event.taskId ?? '') &&
      !(
        (event.historySequence &&
          event.historySequence !== '0' &&
          reached(page.through, event.historySequence)) ||
        eventIdentities(event).some((id) => represented.has(id))
      )
  );
  const events = retained.length === state.events.length ? state.events : retained;
  const statistics =
    state.statistics ??
    (revision === state.historyRevision && !activeTask(target, state.tasks)
      ? page.items?.at(-1)?.completion?.statistics
      : null) ??
    null;
  if (drafts !== state.drafts || events !== state.events || statistics !== state.statistics)
    return { drafts, events, statistics };
}
