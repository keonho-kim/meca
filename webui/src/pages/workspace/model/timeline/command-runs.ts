// Purpose: Fold adjacent Code Mode calls after chronological ordering, retaining each original.
// Pattern: Single-pass presentation reducer over saved and streaming entries.
// Usage: Both timelines join only uninterrupted runs from the same execution and author.
// Related: webui/src/pages/workspace/model/timeline/history-rows.ts, webui/src/pages/workspace/model/timeline/live-timeline.ts.
import type {
  HistoryMessageItem,
  HistoryRowValue,
} from '@/pages/workspace/model/timeline/history-rows';
import { advancesTool, toolStatus } from '@/pages/workspace/model/timeline/tool-status';
import type { EventJson } from '@/shared/api';
import { type CopyKey, isCopyKey } from '@/shared/i18n';

export function codeCall(e?: EventJson) {
  return !!e?.tool && (e.tool.name === 'codemode' || !!e.tool.parentExecutionId);
}

export function commandRuns<T>(
  entries: T[],
  rowOf: (entry: T) => HistoryRowValue | undefined,
  replace: (entry: T, row: HistoryRowValue) => T
) {
  const result: T[] = [];
  let group: HistoryMessageItem[] | undefined;
  for (const entry of entries) {
    const row = rowOf(entry);
    const item = row && 'item' in row ? row.item : undefined;
    const event = item?.event;
    if (!item || !event || !codeCall(event)) {
      group = undefined;
      result.push(entry);
      continue;
    }
    const first = group?.[0]?.event;
    if (
      !group ||
      !first ||
      first.runId !== event.runId ||
      first.agent !== event.agent ||
      (first.taskId && event.taskId && first.taskId !== event.taskId)
    ) {
      group = [];
      result.push(replace(entry, { item, tools: group }));
    }
    if (row && 'item' in row && row.tools) for (const call of row.tools) group.push(call);
    else group.push(item);
  }
  return result;
}

// Observation, I/O, browser, image and app calls stay in the ordinary
// execution group. Only operations that coordinate other actors get a label.
export function commandIntent(name?: string) {
  switch (name) {
    case 'delegate':
      return 'actionDelegate';
    case 'resume_task':
      return 'actionResume';
    case 'stop':
      return 'actionStop';
    case 'swarm_wait':
    case 'wait':
      return 'actionWait';
    case 'add_team_member':
      return 'actionInvite';
    case 'discuss':
    case 'set_work':
    case 'finish_work':
      return 'actionTeam';
    default:
      return 'actionCommands';
  }
}

export type Outcome = { key: CopyKey; count: number; target: string; rank: number };
const delivery = new Set([
  'directed',
  'questionQueued',
  'messageQueued',
  'shared',
  'partialDelivery',
  'unavailable',
]);
const exceptions = new Set([
  'nonzero',
  'claimHeld',
  'unavailable',
  'partialDelivery',
  'inviteUnavailable',
  'processInterrupted',
  'waitBlocked',
]);
const coordination = new Set([
  'reports',
  'waitEnded',
  'stopped',
  'delegated',
  'assigned',
  'resumed',
  'stopRequested',
  'directed',
  'questionQueued',
  'shared',
  'invited',
  'awaiting',
  'resumeAccepted',
  'stopAccepted',
]);
function priority(kind: string) {
  if (exceptions.has(kind)) return 0;
  if (coordination.has(kind)) return 1;
  if (['fileCreated', 'fileUpdated', 'directoryCreated'].includes(kind)) return 2;
  return 3;
}

// A script with host calls is a container. Count its own failure only when
// none of those calls already accounts for the failure.
export function commandCounts(events: EventJson[]) {
  const actions = new Map<ReturnType<typeof commandIntent>, number>();
  const effects = new Map<string, Outcome>();
  const counts = {
    effects,
    actions,
    running: 0,
    complete: 0,
    error: 0,
    skipped: 0,
    interrupted: 0,
  };
  // Groups already share an agent and run. A late start cannot reopen a
  // completed operation, including across history and stream handoff.
  const latest = new Map<string, EventJson>();
  for (const event of events) {
    const id = event.tool?.executionId;
    if (!id || event.kind === 'tool_proposed') continue;
    if (advancesTool(latest.get(id), event)) latest.set(id, event);
  }
  const children = new Map<string, boolean>();
  const settled = new Map<string, NonNullable<EventJson['tool']>['effect']>();
  for (const e of events) {
    if (e.tool?.executionId && latest.get(e.tool.executionId) !== e) continue;
    if (
      e.tool?.executionId &&
      ['reports', 'waitEnded', 'stopped'].includes(e.tool.effect?.kind ?? '')
    )
      settled.set(e.tool.executionId, e.tool.effect);
    const parent = e.tool?.parentExecutionId;
    if (parent) children.set(parent, !!children.get(parent) || toolStatus(e) === 'error');
  }
  for (const e of events) {
    if (e.tool?.executionId && latest.get(e.tool.executionId) !== e) continue;
    if (e.kind === 'tool_proposed') continue;
    const state = toolStatus(e);
    const id = e.tool?.executionId;
    const raw = e.tool?.effect;
    const effect = ['stopRequested', 'awaiting', 'teamWait'].includes(raw?.kind ?? '')
      ? (settled.get(e.tool?.parentExecutionId ?? '') ?? raw)
      : raw;
    const kind = effect?.kind;
    if (
      id &&
      children.has(id) &&
      !(kind && delivery.has(kind)) &&
      (state !== 'error' || children.get(id))
    )
      continue;
    if (kind && (state === 'complete' || kind === 'processStarted')) {
      const key = `effect_${kind}`;
      if (isCopyKey(key)) {
        const target = effect.target ?? '';
        const identity = `${key}/${target}`;
        const stored = effects.get(identity);
        const n = effect.count || 1;
        if (stored) stored.count += n;
        else effects.set(identity, { key, count: n, target, rank: priority(kind) });
        continue;
      }
    }
    const key = commandIntent(e.tool?.name);
    actions.set(key, (actions.get(key) ?? 0) + 1);
    if (e.tool?.phase === 'TOOL_PHASE_INTERRUPTED') counts.interrupted++;
    else if (state === 'pending') counts.running++;
    else counts[state]++;
  }
  return counts;
}
