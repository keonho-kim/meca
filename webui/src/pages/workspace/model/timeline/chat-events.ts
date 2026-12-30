// Purpose: Classify public response events and reconcile live tool calls with saved results.
// Pattern: Pure chat event projection.
// Usage: History, live activity and stream handoff share the same event identities.
// Related: webui/src/pages/workspace/model/timeline/history-rows.ts, webui/src/pages/workspace/ui/chat/live-output.tsx.

import { advancesTool } from '@/pages/workspace/model/timeline/tool-status';
import type { EventJson, HistoryItemJson } from '@/shared/api';

export function isResponseEvent(event: EventJson) {
  return (
    !!event.work || (!!event.message && !['assistant_delta', 'thinking'].includes(event.kind ?? ''))
  );
}
export function isHistoryBoundary(event: EventJson) {
  return ['progress', 'team_progress', 'tool_started'].includes(event.kind ?? '');
}
export function toolIdentity(event?: EventJson) {
  return event?.runId && event.tool?.executionId
    ? JSON.stringify([event.runId, event.agent ?? '', event.tool.executionId])
    : undefined;
}
export function toolGroupIdentity(event?: EventJson) {
  const parent =
    event?.tool?.parentExecutionId ??
    (event?.tool?.name === 'codemode' ? event.tool.executionId : undefined);
  if (event?.runId && parent)
    return JSON.stringify([event.runId, event.agent ?? '', 'code', parent]);
  return event?.runId && event.tool?.batchId
    ? JSON.stringify([event.runId, event.agent ?? '', 'batch', event.tool.batchId])
    : undefined;
}
export function toolGroups(events: EventJson[]): EventJson[][] {
  const groups: EventJson[][] = [],
    batches = new Map<string, EventJson[]>();
  for (const event of events) {
    const key = toolGroupIdentity(event),
      existing = key && batches.get(key);
    if (existing) existing.push(event);
    else {
      const group = [event];
      groups.push(group);
      if (key) batches.set(key, group);
    }
  }
  return groups;
}
export function mergeToolEvents(saved: EventJson[], live: EventJson[]) {
  const merged = new Map(saved.map((event) => [toolIdentity(event), event]));
  for (const event of live) {
    const key = toolIdentity(event),
      previous = merged.get(key);
    if (!key) continue;
    if (!advancesTool(previous, event)) continue;
    merged.set(key, event);
  }
  return [...merged.values()];
}
export function liveActivity(events: EventJson[], history: HistoryItemJson[]) {
  if (!events.length) return events;
  const batches = new Set<string>(),
    saved = new Set<string>(),
    represented = new Set<string>();
  for (const item of history) {
    const batch = toolGroupIdentity(item.event);
    const key = toolIdentity(item.event);
    if (batch) batches.add(batch);
    if (key) saved.add(key);
    for (const id of historyIdentities(item)) represented.add(id);
  }
  const latest = new Map<string, EventJson>();
  for (const event of events) {
    const key = toolIdentity(event);
    if (key && advancesTool(latest.get(key), event)) latest.set(key, event);
  }
  return events.filter((event) => {
    if (['assistant_delta', 'thinking', 'progress', 'team_progress'].includes(event.kind ?? ''))
      return false;
    if (!event.tool && !event.work && !event.notice && !event.message) return false;
    if (eventIdentities(event).some((id) => represented.has(id))) return false;
    const key = toolIdentity(event),
      batch = toolGroupIdentity(event);
    return (
      (!batch || !batches.has(batch)) && (!key || (!saved.has(key) && latest.get(key) === event))
    );
  });
}
export function eventIdentities(event: EventJson) {
  const values: string[] = [];
  if (event.kind === 'user_message' && event.presentation)
    values.push(`user/${event.presentation}`);
  if (event.kind === 'compaction_finished' && event.presentation)
    values.push(`compaction/${event.presentation}`);
  if (event.historySequence && event.historySequence !== '0')
    values.push(`timeline/${event.historySequence}`);
  const ref = event.originalReference ?? event.tool?.reference;
  if (ref?.sessionId && ref.sequence) values.push(`original/${ref.sessionId}/${ref.sequence}`);
  return values;
}

export function historyIdentities(item: HistoryItemJson) {
  const values = item.event ? eventIdentities(item.event) : [];
  if (item.message?.role === 'user' && item.presentation) values.push(`user/${item.presentation}`);
  return values;
}
