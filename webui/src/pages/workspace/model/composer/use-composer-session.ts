// Purpose: Create a conversation on first use and transfer its workspace draft without copying payloads.
// Pattern: Single-flight creation with stale-view rejection.
// Usage: Composer and execution settings prepare a session before submitting work or changing execution mode.
// Related: webui/src/pages/workspace/model/store.ts, webui/src/pages/workspace/api/queries.ts.
import { useEffect, useRef } from 'react';
import { useServerSession } from '@/entities/server-session';
import { changed, stateOptions } from '@/pages/workspace/api/queries';
import { snapshotMetadata } from '@/pages/workspace/api/snapshots';
import { type Target, targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';
import { call, queries } from '@/shared/api';
import { failure } from '@/shared/lib/errors';

export type PrepareSession = (submitting?: boolean) => Promise<Target>;

export function useComposerSession(target: Target, onCreated: (next: Target) => void) {
  const pending = useRef<Promise<Target> | null>(null);
  const alive = useRef(true);
  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);
  const prepare: PrepareSession = async (submitting = false) => {
    if (target.session) return target;
    if (pending.current) return pending.current;
    if (!target.workspace) throw failure('no_session');
    const create = async () => {
      if (useWorkspaceStore.getState().fileDirty) throw failure('draft_changed');
      const reply = await call(target.workspace, { selectSession: { create: true } });
      const session = reply.state.session?.id;
      if (!session) throw failure('invalid_response');
      const next = { workspace: target.workspace, session };
      changed(next);
      const state = useWorkspaceStore.getState();
      if (
        !alive.current ||
        !useServerSession.getState().connected ||
        targetKey(state.selection) !== targetKey(target)
      ) {
        throw new DOMException(failure('cancelled').message, 'AbortError');
      }
      if (state.fileDirty) throw failure('draft_changed');
      // Transfer the latest draft atomically, keeping a single owner for attachments.
      const inputs = { ...state.inputs };
      const input = inputs[targetKey(target)];
      delete inputs[targetKey(target)];
      if (input) inputs[targetKey(next)] = input;
      queries.setQueryData(stateOptions(next).queryKey, snapshotMetadata(reply.state));
      const startingSessions = submitting
        ? new Set(state.startingSessions).add(targetKey(next))
        : state.startingSessions;
      state.set({ inputs, startingSessions });
      onCreated(next);
      return next;
    };
    pending.current = create();
    try {
      return await pending.current;
    } catch (error) {
      pending.current = null;
      throw error;
    }
  };
  return prepare;
}
