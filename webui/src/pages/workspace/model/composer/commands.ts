// Purpose: Route parsed commands and visible controls through the same application actions.
// Pattern: Explicit browser action dispatch.
// Usage: Composer, header and settings shortcuts call these functions.
// Related: internal/commands/browser.go, webui/src/pages/workspace/model/store.ts.

import { reportError } from '@/entities/server-session';
import { startRequest } from '@/pages/workspace/model/composer/submission';
import type { PrepareSession } from '@/pages/workspace/model/composer/use-composer-session';
import {
  emptyInput,
  type Target,
  targetKey,
  useWorkspaceStore,
} from '@/pages/workspace/model/store';
import type { SettingsTab, WorkspaceState } from '@/pages/workspace/model/types';
import { call } from '@/shared/api';
import { failure } from '@/shared/lib/errors';

export function settings(tab: SettingsTab, target: Target) {
  useWorkspaceStore.getState().set({ settings: { tab, target } });
}
export function view(mode: WorkspaceState['mode'], path?: string) {
  const state = useWorkspaceStore.getState();
  if (state.fileDirty) {
    reportError(failure('draft_changed'));
    return false;
  }
  state.set({ mode, ...(mode === 'files' ? { folder: path ?? state.folder } : {}) });
  return true;
}
export type ExecutionMode = 'single' | 'team' | 'swarm';

export function executionMode(value?: { team?: boolean; swarm?: boolean }): ExecutionMode {
  return value?.swarm ? 'swarm' : value?.team ? 'team' : 'single';
}

export function modeSettings(mode: ExecutionMode) {
  return { team: mode === 'team', swarm: mode === 'swarm' };
}

export async function command(
  target: Target,
  text: string,
  prepareSession: PrepareSession
): Promise<Target | false> {
  const reply = await call(target.workspace, { parseInput: { text } });
  const parsed = reply.parsedInput;
  let destination = target;
  switch (parsed.action) {
    case 'mcp':
      settings('mcp', target);
      break;
    case 'model':
      settings('model', target);
      break;
    case 'language':
      useWorkspaceStore.getState().set({ languageMenu: true });
      break;
    case 'dir':
      return view('files', parsed.argument || '.') ? target : false;
    case 'skills':
      return view('skills') ? target : false;
    case 'compact': {
      if (!target.session) throw failure('no_session');
      const state = useWorkspaceStore.getState();
      if (state.fileDirty) throw failure('draft_changed');
      const draft = state.inputs[targetKey(target)];
      const compact = { ...emptyInput(), text: '!compact', revision: draft?.revision ?? 0 };
      if (!(await startRequest(target, compact))) return false;
      if (targetKey(useWorkspaceStore.getState().selection) === targetKey(target)) view('chat');
      return target;
    }
    case 'usage':
      return view('usage') ? target : false;
    case 'mode':
    case 'config':
      destination = target.session ? target : await prepareSession();
      settings('execution', destination);
      break;
    default:
      return false;
  }
  return destination;
}
