// Purpose: Bind conversation selection, creation and navigation to the current workspace.
// Pattern: Route lifecycle hook sharing the active workspace store.
// Usage: WorkspaceShell renders the selected view and the navigation blocker.
// Related: webui/src/pages/workspace/ui/workspace-page.tsx, webui/src/pages/workspace/api/events.ts.
import { useQuery } from '@tanstack/react-query';
import { useBlocker, useNavigate, useRouterState } from '@tanstack/react-router';
import { useCallback, useEffect, useLayoutEffect, useMemo, useState } from 'react';
import { reportError } from '@/entities/server-session';
import { observe } from '@/pages/workspace/api/events';
import { changed, workspaceOptions } from '@/pages/workspace/api/queries';
import { useFileReferences } from '@/pages/workspace/model/files/use-file-references';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { call } from '@/shared/api';

export function useWorkspaceNavigation(connected: boolean) {
  const route = useNavigate();
  const params = useRouterState({ select: (state) => state.matches.at(-1)?.params }) as {
    workspaceId?: string;
    sessionId?: string;
  };
  const target = useMemo(
    () => ({ workspace: params.workspaceId ?? '', session: params.sessionId ?? '' }),
    [params.workspaceId, params.sessionId]
  );
  useFileReferences(target);
  const workspaces = useQuery(workspaceOptions());
  const removed = useWorkspaceStore((s) => s.removedTarget);
  const composerTarget = useMemo(
    () =>
      removed?.workspace === target.workspace && removed.session === target.session
        ? { workspace: target.workspace, session: '' }
        : target,
    [removed, target]
  );
  const fileDirty = useWorkspaceStore((s) => s.fileDirty);
  const [creating, setCreating] = useState(false);
  const navigation = useBlocker({
    shouldBlockFn: () => fileDirty,
    withResolver: true,
    // Root owns document-exit warnings for files, composer drafts and queues.
    enableBeforeUnload: false,
  });
  const navigate = useCallback(
    (next: Target) => {
      if (next.session)
        void route({
          to: '/w/$workspaceId/c/$sessionId',
          params: { workspaceId: next.workspace, sessionId: next.session },
        });
      else void route({ to: '/w/$workspaceId', params: { workspaceId: next.workspace } });
    },
    [route]
  );
  useEffect(() => {
    if (!target.workspace && workspaces.data?.defaultId)
      navigate({ workspace: workspaces.data.defaultId, session: '' });
  }, [target.workspace, workspaces.data?.defaultId, navigate]);
  useLayoutEffect(() => {
    const state = useWorkspaceStore.getState();
    // Resolving the initial workspace is not a user-initiated conversation
    // switch. Preserve a tab chosen while its identity was still loading.
    const initial = !state.selection.workspace && !!target.workspace && !target.session;
    state.set({
      selection: target,
      boardHidden: false,
      drafts: {},
      events: [],
      statistics: null,
      mode: initial ? state.mode : 'chat',
    });
  }, [target]);
  useEffect(() => {
    if (!target.workspace || !connected) return;
    return observe(target);
  }, [target, connected]);
  useEffect(() => {
    if (removed?.workspace === target.workspace && removed.session === target.session && !fileDirty)
      navigate({ workspace: target.workspace, session: '' });
  }, [removed, target, fileDirty, navigate]);
  const create = async (workspace: string) => {
    if (creating || fileDirty) return;
    setCreating(true);
    try {
      const reply = await call(workspace, { selectSession: { create: true } });
      const id = reply.state.session?.id;
      if (id) {
        changed({ workspace, session: id });
        navigate({ workspace, session: id });
      }
    } catch (error) {
      reportError(error);
    } finally {
      setCreating(false);
    }
  };
  return { target, composerTarget, workspaces, navigate, navigation, create };
}
