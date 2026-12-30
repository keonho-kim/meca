// Purpose: Commit native snapshots and event projections, returning the accepted frames.
// Pattern: Zustand stream projection slice.
// Usage: The workspace store composes this state with input and view slices.
// Related: webui/src/pages/workspace/model/stream/stream-projection.ts.

import type { StateCreator } from 'zustand';
import { setServerLanguage } from '@/entities/server-session';
import { acknowledgeHistory } from '@/pages/workspace/model/stream/history-handoff';
import { snapshotDrafts } from '@/pages/workspace/model/stream/stream-drafts';
import { applyEvents } from '@/pages/workspace/model/stream/stream-projection';
import { snapshotTasks } from '@/pages/workspace/model/stream/task-state';
import type { WorkspaceState } from '@/pages/workspace/model/types';

type StreamSlice = Pick<
  WorkspaceState,
  | 'replayCursor'
  | 'completionThrough'
  | 'historyRevision'
  | 'statistics'
  | 'drafts'
  | 'tasks'
  | 'events'
  | 'bootstrap'
  | 'receive'
  | 'acknowledgeHistory'
>;
export const createStreamSlice: StateCreator<WorkspaceState, [], [], StreamSlice> = (set, get) => ({
  replayCursor: '',
  completionThrough: '0',
  historyRevision: 0,
  statistics: null,
  drafts: {},
  tasks: {},
  events: [],
  bootstrap: (target, snapshot) => {
    if (snapshot.language) setServerLanguage(snapshot.language);
    const previous = get();
    const revision = previous.historyRevision + 1;
    const tasks = snapshotTasks(previous.tasks, target, snapshot, revision);
    const sameServer =
      !!previous.replayCursor &&
      previous.replayCursor.split(':')[0] === snapshot.cursor?.split(':')[0];
    const sameConversation =
      previous.selection.workspace === target.workspace &&
      previous.selection.session === target.session;
    set({
      historyRevision: revision,
      replayCursor: snapshot.cursor ?? '',
      completionThrough:
        snapshot.task?.code === 'completion_not_saved'
          ? null
          : (snapshot.task?.historyThrough ?? '0'),
      drafts: target.session
        ? snapshotDrafts(
            snapshot,
            revision,
            sameServer && sameConversation ? previous.drafts : undefined
          )
        : {},
      statistics: snapshot.execution?.statistics ?? null,
      tasks,
      events: (snapshot.activity ?? []).filter((e) => e.kind !== 'compaction_started'),
    });
  },
  receive: (batch) => {
    const result = applyEvents(get(), batch);
    set(result.state);
    return result.accepted;
  },
  acknowledgeHistory: (target, revision, page) => {
    const patch = acknowledgeHistory(get(), target, revision, page);
    if (patch) set(patch);
  },
});
