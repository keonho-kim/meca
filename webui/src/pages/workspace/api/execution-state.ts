// Purpose: Reconcile execution preferences and individual Swarm rows with cached conversation state.
// Pattern: Session-scoped event projection with snapshot recovery on a gap.
// Usage: Event delivery and settings replies use the same preference projection.
// Related: webui/src/pages/workspace/api/event-cache.ts, webui/src/pages/workspace/api/queries.ts.
import { invalidate } from '@/pages/workspace/api/cache-refresh';
import { stateOptions } from '@/pages/workspace/api/queries';
import { olderCursor } from '@/pages/workspace/api/snapshots';
import type { Target } from '@/pages/workspace/model/store';
import { call, type EventJson, queries, type SnapshotJson } from '@/shared/api';

type Preferences = NonNullable<EventJson['preferences']>;

export function applyPreferences(target: Target, preferences: Preferences, cursor?: string) {
  const { team = false, swarm = false, swarmConcurrency } = preferences;
  if (swarmConcurrency) {
    queries.setQueriesData<SnapshotJson>(
      { queryKey: ['state'], predicate: (q) => q.queryKey.length === 3 },
      (old) =>
        old && !olderCursor(cursor, old.cursor) && old.swarmConcurrency !== swarmConcurrency
          ? { ...old, swarmConcurrency, cursor: cursor ?? old.cursor }
          : old
    );
  }
  queries.setQueryData<SnapshotJson>(stateOptions(target).queryKey, (old) => {
    if (!old || olderCursor(cursor, old.cursor) || (!!old.team === team && !!old.swarm === swarm))
      return old;
    return {
      ...old,
      cursor: cursor ?? old.cursor,
      team,
      swarm,
      assignments: !!old.swarm === swarm ? old.assignments : [],
    };
  });
}

export async function savePreferences(target: Target, patch: Preferences) {
  try {
    const { state } = await call(target.workspace, {
      setSettings: { sessionId: target.session, ...patch },
    });
    applyPreferences(
      target,
      {
        team: state.team,
        swarm: state.swarm,
        swarmConcurrency: patch.swarmConcurrency === undefined ? undefined : state.swarmConcurrency,
      },
      state.cursor
    );
  } catch (error) {
    // A failed reply may follow a committed session change.
    invalidate(stateOptions(target).queryKey);
    throw error;
  }
}

export function applyAssignments(target: Target, event: EventJson) {
  const key = stateOptions(target).queryKey;
  const update = event.assignmentUpdate;
  const rows = update?.rows;
  const old = queries.getQueryData<SnapshotJson>(key);
  if (!old || olderCursor(event.cursor, old.cursor)) return;
  if ((!rows?.length && !update?.replace) || !old.swarm) {
    invalidate(key);
    return;
  }
  if (update?.replace) {
    queries.setQueryData(key, {
      ...old,
      cursor: event.cursor ?? old.cursor,
      assignments: rows ?? [],
    });
    return;
  }
  const current = old.assignments ?? [];
  let assignments: typeof current | undefined;
  for (const row of rows ?? []) {
    const source = assignments ?? current;
    const index = row.slot ? row.slot - 1 : source.findIndex((item) => item.id === row.id);
    const previous = source[index];
    if (index === source.length && row.revision === 1 && row.title) {
      assignments ??= current.slice();
      assignments.push(row);
      continue;
    }
    if (
      !previous ||
      previous.id !== row.id ||
      !row.revision ||
      row.revision > (previous.revision ?? 0) + 1
    ) {
      invalidate(key);
      return;
    }
    if (row.revision <= (previous.revision ?? 0)) continue;
    assignments ??= current.slice();
    assignments[index] = { ...row, title: row.title ?? previous.title };
  }
  if (assignments)
    queries.setQueryData(key, { ...old, cursor: event.cursor ?? old.cursor, assignments });
}
