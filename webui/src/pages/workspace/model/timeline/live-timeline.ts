// Purpose: Interleave saved rows, live generations and activity at stable display positions.
// Pattern: Pure bounded timeline projection with stable lifecycle identities.
// Usage: LiveOutput renders this sequence; completed tools retain their start position.
// Related: webui/src/pages/workspace/model/timeline/chat-events.ts, webui/src/pages/workspace/model/stream/stream-projection.ts.

import type { DraftPosition } from '@/pages/workspace/model/stream/draft-positions';
import {
  liveActivity,
  toolGroupIdentity,
  toolGroups,
  toolIdentity,
} from '@/pages/workspace/model/timeline/chat-events';
import { codeCall, commandRuns } from '@/pages/workspace/model/timeline/command-runs';
import {
  type HistoryRowValue,
  historyMessage,
  orderedRows,
} from '@/pages/workspace/model/timeline/history-rows';
import { orderPresentation } from '@/pages/workspace/model/timeline/presentation-order';
import type { EventJson, HistoryItemJson } from '@/shared/api';

export type LiveEntry =
  | { kind: 'history'; key: string; row: HistoryRowValue; sequence: bigint }
  | { kind: 'draft'; key: string; draft: DraftPosition; sequence: bigint }
  | { kind: 'activity'; key: string; events: EventJson[]; sequence: bigint };

const sequence = (value?: string) => BigInt(value ?? '0');
export function liveTimeline(
  drafts: DraftPosition[],
  events: EventJson[],
  history: HistoryItemJson[],
  taskOrder: string[] = [],
  savedRows: HistoryRowValue[] = orderedRows(history)
): LiveEntry[] {
  const positions = new Map<string, bigint>();
  for (const event of events) {
    const key = toolGroupIdentity(event) ?? toolIdentity(event);
    if (key && !positions.has(key)) positions.set(key, sequence(event.sequence));
  }
  const entries: LiveEntry[] = drafts
    .filter((draft) => draft.visible)
    .map((draft) => ({
      kind: 'draft',
      key: draft.presentation ?? `draft/${draft.task}/${draft.agent}/${draft.generation}`,
      draft,
      sequence: sequence(draft.startSequence),
    }));
  for (const group of toolGroups(liveActivity(events, history))) {
    const event = group[0];
    if (!event) continue;
    const identity = toolGroupIdentity(event) ?? toolIdentity(event);
    entries.push({
      kind: 'activity',
      events: group,
      key:
        identity ??
        event.presentation ??
        `event/${event.taskId}/${event.sequence ?? event.historySequence ?? event.cursor}`,
      sequence: (identity && positions.get(identity)) || sequence(event.sequence),
    });
  }
  const occupied = new Set(entries.map((entry) => entry.key));
  const saved = savedRows
    .map((row): LiveEntry => {
      const item = 'item' in row ? row.item : undefined;
      return {
        kind: 'history',
        row,
        key:
          (item?.event && (toolGroupIdentity(item.event) ?? toolIdentity(item.event))) ??
          item?.presentation ??
          `history/${item?.sequence ?? ('sequence' in row ? row.sequence : '')}`,
        sequence: sequence(item?.sequence ?? ('sequence' in row ? row.sequence : undefined)),
      };
    })
    .filter((entry) => !occupied.has(entry.key));
  const tasks = new Map(taskOrder.map((task, index) => [task, index]));
  const task = (entry: LiveEntry) =>
    entry.kind === 'draft'
      ? entry.draft.task
      : entry.kind === 'activity'
        ? (entry.events[0]?.taskId ?? '')
        : '';
  entries.sort((a, b) => {
    const order = (tasks.get(task(a)) ?? 0) - (tasks.get(task(b)) ?? 0);
    return order || (a.sequence < b.sequence ? -1 : a.sequence > b.sequence ? 1 : 0);
  });
  const ordered = orderPresentation([...saved, ...entries], (entry) =>
    entry.kind === 'draft'
      ? entry.draft.presentation
      : entry.kind === 'activity'
        ? entry.events[0]?.presentation
        : 'item' in entry.row
          ? (entry.row.item.presentation ?? entry.row.item.event?.presentation)
          : undefined
  );
  return commandRuns<LiveEntry>(
    ordered,
    (entry) => {
      if (entry.kind === 'history') return entry.row;
      if (entry.kind !== 'activity' || !codeCall(entry.events[0])) return;
      const tools = entry.events.map((event) =>
        historyMessage({ event, sequence: event.historySequence, presentation: event.presentation })
      );
      return tools[0] ? { item: tools[0], tools } : undefined;
    },
    (entry, row) => ({ kind: 'history', row, key: entry.key, sequence: entry.sequence })
  );
}
