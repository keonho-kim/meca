// Purpose: Coalesce live text and usage while delivering task control events immediately.
// Pattern: Multiplexed browser observer lifecycle with urgent application event delivery.
// Usage: WorkspaceShell owns the observer; committed receipts gate cache and queue effects.
// Related: webui/src/pages/workspace/model/stream/stream-projection.ts, webui/src/pages/workspace/model/composer/followups.ts.

import { reportError } from '@/entities/server-session';
import { invalidate } from '@/pages/workspace/api/cache-refresh';
import { projectEventCache } from '@/pages/workspace/api/event-cache';
import { subscribeEventStream } from '@/pages/workspace/api/observer';
import { stateOptions } from '@/pages/workspace/api/queries';
import { readSnapshot, snapshotMetadata } from '@/pages/workspace/api/snapshots';
import { completed } from '@/pages/workspace/model/composer/followups';
import { recordTask, terminal } from '@/pages/workspace/model/composer/submission';
import { refreshReferences } from '@/pages/workspace/model/files/file-references';
import { forgetConversation } from '@/pages/workspace/model/navigation/deletion';
import {
  type Target,
  type TaskView,
  targetKey,
  useWorkspaceStore,
} from '@/pages/workspace/model/store';
import {
  chatPresentationBlocked,
  observeChatPresentation,
} from '@/pages/workspace/model/timeline/presentation';
import type { EventJson, SnapshotJson } from '@/shared/api';
import { call, parseNotification, queries } from '@/shared/api';
import { ApiError, failure } from '@/shared/lib/errors';

export function observe(target: Target) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let batch: EventJson[] = [];
  let batchBytes = 0;
  let initialized = false;
  const discardBatch = () => {
    if (timer) clearTimeout(timer);
    timer = undefined;
    batch = [];
    batchBytes = 0;
  };
  const flush = (control?: EventJson) => {
    const values = batch;
    discardBatch();
    if (control) values.push(control);
    const accepted = useWorkspaceStore.getState().receive(values);
    if (!control || accepted.at(-1) !== control) return;
    projectEventCache([control]);
    const owner = { workspace: control.workspaceId ?? '', session: control.sessionId ?? '' };
    if (control.kind === 'session_deleted') forgetConversation(owner);
    if (control.kind === 'request_finished')
      completed(
        owner,
        control.taskId ?? '',
        control.outcome?.status ?? '',
        control.errorCode ?? ''
      );
  };
  const acceptSnapshot = (snapshot: SnapshotJson) => {
    discardBatch();
    useWorkspaceStore.getState().bootstrap(target, snapshot);
    queries.setQueryData(stateOptions(target).queryKey, snapshotMetadata(snapshot));
    if (initialized) {
      invalidate(['capabilities']);
      invalidate(['workspaces']);
      invalidate(['sessions']);
      invalidate(['usage-report']);
      invalidate(['state', 'default-model']);
      if (target.session) void refreshReferences(target).catch(reportError);
    }
    initialized = true;
    if (target.session) {
      invalidate(['history', target.workspace, target.session, '0']);
      invalidate(['session-usage', target.workspace, target.session]);
    }
  };
  const acceptEvent = (raw: unknown) => {
    const event = parseNotification(raw).event;
    if (!event || event.kind === 'heartbeat') return;
    if (event.kind !== 'assistant_delta' && event.kind !== 'usage_progress') {
      flush(event);
      return;
    }
    if (event.workspaceId !== target.workspace || event.sessionId !== target.session) return;
    batch.push(event);
    batchBytes += 2 * ((event.message?.text?.length ?? 0) + (event.message?.thinking?.length ?? 0));
    if (batch.length >= 128 || batchBytes >= 256 * 1024) flush();
    else if (!timer) timer = setTimeout(flush, chatPresentationBlocked() ? 250 : 33);
  };
  const releasePresentation = observeChatPresentation(() => {
    if (!chatPresentationBlocked()) flush();
  });
  const close = subscribeEventStream({
    connect: async (signal) => {
      const pending = queuedPredecessors();
      const snapshot = await readSnapshot(target, signal);
      signal.throwIfAborted();
      if (!snapshot.cursor || snapshot.workspaceId !== target.workspace)
        throw failure('invalid_response');
      acceptSnapshot(snapshot);
      void reconcileQueues(pending, signal);
      return {
        url: `/v1/events?cursor=${encodeURIComponent(snapshot.cursor)}&workspace_id=${encodeURIComponent(target.workspace)}&session_id=${encodeURIComponent(target.session)}`,
        events: {
          event: acceptEvent,
          snapshot: (raw: unknown) => {
            const next = parseNotification(raw).snapshot;
            if (!next?.cursor || next.workspaceId !== target.workspace)
              throw failure('invalid_response');
            acceptSnapshot(next);
            invalidate(['workspaces']);
          },
        },
      };
    },
    status: (streamStatus) => useWorkspaceStore.getState().set({ streamStatus }),
    failed: (error) => {
      reportError(error);
      return (
        !(error instanceof ApiError) ||
        [
          'network',
          'unavailable',
          'resource_exhausted',
          'invalid_response',
          'read_timeout',
        ].includes(error.code)
      );
    },
  });
  return () => {
    close();
    releasePresentation();
    discardBatch();
  };
}

function queuedPredecessors() {
  const state = useWorkspaceStore.getState(),
    tasks = new Map<string, TaskView>();
  for (const task of Object.values(state.tasks)) {
    const key = targetKey(task),
      previous = tasks.get(key);
    if (
      state.queues[key]?.length &&
      (!previous || terminal(previous.status) || !terminal(task.status))
    )
      tasks.set(key, task);
  }
  return [...tasks.values()];
}

async function reconcileQueues(tasks: TaskView[], signal: AbortSignal) {
  const stopped = () => signal.aborted;
  for (const previous of tasks) {
    if (stopped()) return;
    try {
      const reply = await call(previous.workspace, { taskStatus: { taskId: previous.id } }, signal);
      if (stopped()) continue;
      recordTask(previous, reply.task);
      if (terminal(reply.task.status ?? ''))
        completed(previous, previous.id, reply.task.outcome ?? '', reply.task.code ?? '');
    } catch (error) {
      if (!stopped()) reportError(error);
    }
  }
}
