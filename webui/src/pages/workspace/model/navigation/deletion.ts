// Purpose: Remove deleted conversation content from browser caches and transient request owners.
// Pattern: Explicit local deletion transition.
// Usage: Sidebar receipts and server deletion events share this idempotent cleanup.
// Related: webui/src/pages/workspace/api/queries.ts, webui/src/pages/workspace/model/store.ts, webui/src/pages/workspace/model/composer/submission.ts.

import { clearFollowupsTarget } from '@/pages/workspace/model/composer/followups';
import { clearPendingTarget } from '@/pages/workspace/model/composer/submission';
import { cancelReferenceTarget } from '@/pages/workspace/model/files/reference-queue';
import { type Target, targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';
import { queries } from '@/shared/api';

function ownedRead(key: readonly unknown[], target: Target) {
  return (
    ['history', 'state', 'original', 'thumbnail', 'session-usage'].includes(String(key[0])) &&
    key[1] === target.workspace &&
    key[2] === target.session
  );
}

// Finish finite reads of this session before requesting its exclusive
// deletion lease. A live stream or another workspace must never block it.
export async function finishConversationReads(target: Target) {
  const pending = queries.getQueryCache().findAll({
    fetchStatus: 'fetching',
    predicate: ({ queryKey: key }) =>
      ownedRead(key, target) || (key[0] === 'sessions' && key[1] === target.workspace),
  });
  await Promise.allSettled(pending.flatMap((query) => query.promise ?? []));
}

export function forgetConversation(target: Target) {
  cancelReferenceTarget(target);
  clearPendingTarget(target);
  clearFollowupsTarget(target);
  const state = useWorkspaceStore.getState(),
    key = targetKey(target);
  const inputs = { ...state.inputs },
    queues = { ...state.queues },
    pausedQueues = { ...state.pausedQueues };
  delete inputs[key];
  delete queues[key];
  delete pausedQueues[key];
  const selected =
    state.selection.workspace === target.workspace && state.selection.session === target.session;
  state.set({
    inputs,
    queues,
    pausedQueues,
    removedTarget: target,
    ...(selected ? { drafts: {}, events: [], statistics: null } : {}),
    tasks: Object.fromEntries(
      Object.entries(state.tasks).filter(
        ([, task]) => task.workspace !== target.workspace || task.session !== target.session
      )
    ),
  });
  queries.removeQueries({ predicate: (query) => ownedRead(query.queryKey, target) });
}
