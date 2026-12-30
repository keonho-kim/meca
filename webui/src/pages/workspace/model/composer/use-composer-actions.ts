// Purpose: Own the active draft's transitions from selection through submission or cancellation.
// Pattern: One in-flight command per mounted composer with a session handoff.
// Usage: Composer delegates its keyboard and button actions to this hook.
// Related: webui/src/pages/workspace/model/composer/use-composer-session.ts, webui/src/pages/workspace/model/composer/execution.ts.
import { useQuery } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { reportError, useServerSession } from '@/entities/server-session';
import { savePreferences } from '@/pages/workspace/api/execution-state';
import {
  capabilitiesOptions,
  defaultModelOptions,
  stateOptions,
} from '@/pages/workspace/api/queries';
import {
  command,
  type ExecutionMode,
  executionMode,
  modeSettings,
  settings,
  view,
} from '@/pages/workspace/model/composer/commands';
import { send } from '@/pages/workspace/model/composer/execution';
import { admitSubmission } from '@/pages/workspace/model/composer/submission-limits';
import { useComposerSession } from '@/pages/workspace/model/composer/use-composer-session';
import { waitSelections } from '@/pages/workspace/model/files/reference-queue';
import {
  emptyInput,
  type Target,
  targetKey,
  useWorkspaceStore,
} from '@/pages/workspace/model/store';
import { activeTask } from '@/pages/workspace/model/stream/task-state';
import { cancelTask, queries } from '@/shared/api';
import { failure } from '@/shared/lib/errors';

export function useComposerActions(target: Target, onCreated: (next: Target) => void) {
  const prepareSession = useComposerSession(target, onCreated);
  const input = useWorkspaceStore((s) => s.inputs[targetKey(target)]) ?? emptyInput();
  const task = useWorkspaceStore((state) => activeTask(target, state.tasks));
  const starting = useWorkspaceStore((s) => !!s.startingSessions?.has(targetKey(target)));
  const hasInput = !!(input.text.trim() || input.files.length);
  const pending = useRef(false);
  const [submitting, setBusy] = useState(false);
  const busy = submitting || starting;
  const state = useQuery({
    ...stateOptions(target),
    enabled: !!target.session,
    select: ({ model, swarm, team }) => ({ model, swarm, team }),
  });
  const defaultModel = useQuery({ ...defaultModelOptions, enabled: !target.session });
  const capabilities = useQuery(capabilitiesOptions);
  const model = (target.session ? state.data : defaultModel.data)?.model?.model;
  const mode = executionMode(state.data);

  async function run(action: () => Promise<unknown>) {
    if (pending.current || starting || !target.workspace) return;
    pending.current = true;
    setBusy(true);
    try {
      await action();
    } catch (error) {
      reportError(error);
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }

  const submit = (reserve = false) =>
    run(async () => {
      if (!hasInput) return;
      if (input.text.trimStart().startsWith('!')) {
        const commandTarget = await command(target, input.text, prepareSession);
        if (commandTarget) {
          const store = useWorkspaceStore.getState();
          if (store.inputs[targetKey(commandTarget)]?.text === input.text)
            store.patchInput(commandTarget, { text: '' });
        }
        return;
      }
      // A newly navigated conversation can accept input before its first
      // snapshot arrives. Join the existing queries instead of treating an
      // unresolved model as an empty configuration.
      const [snapshot, limits] = await Promise.all([
        target.session
          ? queries.ensureQueryData(stateOptions(target))
          : queries.ensureQueryData(defaultModelOptions),
        queries.ensureQueryData(capabilitiesOptions),
        waitSelections(target),
      ]);
      const current = useWorkspaceStore.getState();
      if (
        !useServerSession.getState().connected ||
        targetKey(current.selection) !== targetKey(target)
      )
        return;
      if (current.fileDirty) throw failure('draft_changed');
      if (!snapshot.model?.model) {
        settings('model', target);
        return;
      }
      const captured = current.inputs[targetKey(target)] ?? input;
      await admitSubmission(captured, limits);
      const destination = await prepareSession(true);
      try {
        if (await send(destination, captured, reserve)) view('chat');
      } finally {
        const store = useWorkspaceStore.getState();
        if (!target.session && store.startingSessions) {
          const startingSessions = new Set(store.startingSessions);
          startingSessions.delete(targetKey(destination));
          store.set({ startingSessions });
        }
      }
    });

  return {
    input,
    task,
    starting,
    hasInput,
    busy,
    mode,
    model,
    capabilities: capabilities.data,
    submit,
    chooseMode: (next: ExecutionMode) =>
      run(async () => {
        if (mode !== next) await savePreferences(await prepareSession(), modeSettings(next));
      }),
    stop: () => task && run(() => cancelTask(target.workspace, task.id)),
    chooseCommand: (id: string) => run(() => command(target, id, prepareSession)),
  };
}
