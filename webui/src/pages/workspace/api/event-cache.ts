// Purpose: Apply authoritative task facts before scheduling scoped metadata refreshes.
// Pattern: Event-to-query projection.
// Usage: The ordered event observer projects each batch after the workspace reducer.
// Related: webui/src/pages/workspace/api/events.ts, webui/src/pages/workspace/api/cache-refresh.ts.
import { reportError } from '@/entities/server-session';
import { invalidate } from '@/pages/workspace/api/cache-refresh';
import { applyAssignments, applyPreferences } from '@/pages/workspace/api/execution-state';
import { stateOptions } from '@/pages/workspace/api/queries';
import { refreshReferences } from '@/pages/workspace/model/files/file-references';
import { consumeMutation } from '@/pages/workspace/model/files/mutation-correlation';
import { targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';
import { isHistoryBoundary, isResponseEvent } from '@/pages/workspace/model/timeline/chat-events';
import type { EventJson, SnapshotJson } from '@/shared/api';
import { queries } from '@/shared/api';

export function projectEventCache(events: EventJson[]) {
  const references = new Map<string, { workspace: string; session: string }>();
  const sessions = new Set<string>(),
    histories = new Map<string, string[]>();
  let workspaces = false,
    settings = false;
  for (const event of events) {
    const workspace = event.workspaceId ?? '',
      session = event.sessionId ?? '';
    const target = { workspace, session },
      started = event.kind === 'request_started',
      finished = event.kind === 'request_finished';
    if (event.kind === 'mcp_input') {
      invalidate(['mcp-input', workspace]);
      continue;
    }
    if (event.kind === 'settings_changed' && event.preferences) {
      applyPreferences(target, event.preferences, event.cursor);
      continue;
    }
    if (event.kind === 'swarm_changed') {
      applyAssignments(target, event);
      continue;
    }
    if (event.kind === 'file_references_changed' && !consumeMutation(target, event.mutationKey)) {
      const state = useWorkspaceStore.getState();
      if (state.inputs[targetKey(target)] || targetKey(state.selection) === targetKey(target))
        references.set(targetKey(target), target);
    }
    const lifecycle = ['session_opened', 'session_closed', 'session_deleted'].includes(
      event.kind ?? ''
    );
    if (started || finished) {
      queries.setQueryData<SnapshotJson>(stateOptions(target).queryKey, (old) => {
        if (!old) return old;
        const task = {
          id: event.taskId,
          sessionId: session,
          status: event.status ?? (started ? 'running' : 'answered'),
          outcome: event.outcome?.status,
          historyThrough: event.historyThrough,
          code: event.errorCode,
        };
        return {
          ...old,
          ...(started && old.swarm ? { assignments: [] } : {}),
          task,
          tasks: [
            ...(old.tasks ?? []).filter((value) => value.id !== task.id),
            ...(started ? [task] : []),
          ],
          execution: started
            ? {
                taskId: task.id,
                session: old.session,
                model: old.model,
                team: old.team,
                startedAt: event.occurredAt,
              }
            : old.execution,
        };
      });
    }
    if (started || finished || lifecycle) {
      sessions.add(workspace);
      workspaces = true;
    }
    if (finished || event.kind === 'session_opened' || event.kind === 'session_deleted') {
      invalidate(['usage-report', '', '']);
      if (finished) invalidate(['usage-report', workspace, session]);
    }
    if (
      started ||
      finished ||
      event.kind === 'draft_reset' ||
      isHistoryBoundary(event) ||
      isResponseEvent(event)
    )
      histories.set(`${workspace}/${session}`, ['history', workspace, session, '0']);
    if (finished) {
      const key = ['session-usage', workspace, session];
      if (event.statistics?.sessionUsage) queries.setQueryData(key, event.statistics.sessionUsage);
      invalidate(key);
    }
    if (event.kind === 'settings_changed') settings = true;
    if (event.kind === 'model_changed' || event.kind === 'model_unavailable') {
      invalidate(stateOptions(target).queryKey);
      invalidate(['capabilities']);
    }
  }
  for (const target of references.values()) void refreshReferences(target).catch(reportError);
  for (const workspace of sessions) invalidate(['sessions', workspace]);
  for (const key of histories.values()) invalidate(key);
  if (workspaces) invalidate(['workspaces']);
  if (settings) {
    invalidate(['state']);
    invalidate(['capabilities']);
  }
}
