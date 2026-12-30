// Purpose: Distinguish direct steering from separately admitted browser follow-ups.
// Pattern: Explicit input dispatch.
// Usage: Composer uses send; queued requests use submission.startRequest directly.
// Related: webui/src/pages/workspace/model/composer/submission.ts, webui/src/pages/workspace/model/composer/followups.ts.

import { changed } from '@/pages/workspace/api/queries';
import { startRequest } from '@/pages/workspace/model/composer/submission';
import { waitSelections } from '@/pages/workspace/model/files/reference-queue';
import {
  emptyInput,
  type Input,
  type Target,
  targetKey,
  useWorkspaceStore,
} from '@/pages/workspace/model/store';
import { activeTask } from '@/pages/workspace/model/stream/task-state';
import { call } from '@/shared/api';
import { failure } from '@/shared/lib/errors';
export async function send(target: Target, input: Input, reserve = false): Promise<boolean> {
  if (!target.session) throw failure('no_session');
  if (!input.text.trim() && !input.files.length) throw failure('input_empty');
  await waitSelections(target);
  const task = activeTask(target, useWorkspaceStore.getState().tasks);
  if (task && (reserve || input.files.length))
    return useWorkspaceStore.getState().enqueue(target, input);
  if (task) {
    // The event can arrive before the HTTP acknowledgement. Queue a compact
    // local preview first and retire it on the ordered user event.
    // Detach the preview from the draft and keep an identity for rollback,
    // even when two directions have identical text.
    const direction = { preview: Array.from(input.text.slice(0, 320)).slice(0, 160).join('') };
    useWorkspaceStore.setState(({ tasks }) => ({
      tasks: {
        ...tasks,
        [task.id]: { ...task, directions: [...(task.directions ?? []), direction] },
      },
    }));
    try {
      await call(target.workspace, {
        steer: { taskId: task.id, text: input.text, paths: input.paths },
      });
    } catch (error) {
      useWorkspaceStore.setState(({ tasks }) => {
        const current = tasks[task.id];
        if (!current?.directions?.includes(direction)) return {};
        return {
          tasks: {
            ...tasks,
            [task.id]: {
              ...current,
              directions: current.directions.filter((item) => item !== direction),
            },
          },
        };
      });
      throw error;
    }
    const current = useWorkspaceStore.getState().inputs[targetKey(target)] ?? emptyInput();
    if (current.revision === input.revision)
      useWorkspaceStore.getState().patchInput(target, { text: '', files: [] });
    changed(target);
    return true;
  }
  return startRequest(target, input);
}
