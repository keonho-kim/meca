// Purpose: Index immutable task sets and retain terminal history without evicting live work.
// Pattern: Weakly cached presentation projection.
// Usage: Composer, metrics and navigation select tasks without scanning on each token.
// Related: webui/src/pages/workspace/model/stream/stream-projection.ts, webui/src/pages/workspace/model/types.ts.

import { withPhase } from '@/pages/workspace/model/stream/task-phase';
import { presentationGroup } from '@/pages/workspace/model/timeline/presentation-order';
import { type Target, type TaskView, targetKey } from '@/pages/workspace/model/types';
import type { EventJson, SnapshotJson } from '@/shared/api';

export function isActiveTask(status: string) {
  return status === 'running' || status === 'accepted' || status === 'canceling';
}
const indices = new WeakMap<
  Record<string, TaskView>,
  {
    targets: Map<string, TaskView>;
    workspaces: Map<string, TaskView[]>;
  }
>();
function index(tasks: Record<string, TaskView>) {
  let value = indices.get(tasks);
  if (!value) {
    value = { targets: new Map(), workspaces: new Map() };
    for (const task of Object.values(tasks)) {
      if (!isActiveTask(task.status)) continue;
      const key = targetKey(task);
      if (!value.targets.has(key)) value.targets.set(key, task);
      const list = value.workspaces.get(task.workspace) ?? [];
      list.push(task);
      value.workspaces.set(task.workspace, list);
    }
    indices.set(tasks, value);
  }
  return value;
}
const emptyTasks: TaskView[] = [];
export function activeTask(target: Target, tasks: Record<string, TaskView>) {
  return index(tasks).targets.get(targetKey(target));
}
export function workspaceTasks(workspace: string, tasks: Record<string, TaskView>) {
  return index(tasks).workspaces.get(workspace) ?? emptyTasks;
}
export function trimTasks(tasks: Record<string, TaskView>) {
  let remove = Object.keys(tasks).length - 1024;
  if (remove <= 0) return;
  for (const [id, task] of Object.entries(tasks)) {
    if (!isActiveTask(task.status)) {
      delete tasks[id];
      if (--remove === 0) break;
    }
  }
}

// Reconnect and live delivery share participant and presentation updates.
function observe(task: TaskView, event: EventJson) {
  const updated = withPhase(task, event);
  if (event.presentation && !updated.presentationGroup)
    return { ...updated, presentationGroup: presentationGroup(event.presentation) };
  return updated;
}

export function updateTask(previous: TaskView | undefined, event: EventJson) {
  if (!event.taskId) return previous;
  let task = previous;
  if (event.kind === 'request_started' || event.kind === 'request_finished') {
    task = {
      ...(event.kind === 'request_started' &&
        previous?.directions && { directions: previous.directions }),
      id: event.taskId,
      workspace: event.workspaceId ?? '',
      session: event.sessionId ?? '',
      status: event.status ?? 'running',
      historyThrough: event.historyThrough,
    };
  }
  if (!task) return;
  if (task.directions?.length && event.kind === 'user_message')
    task = { ...task, directions: task.directions.slice(1) };
  return observe(task, event);
}

export function snapshotTasks(
  previous: Record<string, TaskView>,
  target: Target,
  snapshot: SnapshotJson,
  revision: number
) {
  const tasks = { ...previous };
  for (const [id, task] of Object.entries(tasks))
    if (target.session && task.workspace === target.workspace && task.session === target.session)
      delete tasks[id];
  for (const task of [...(snapshot.tasks ?? []), ...(snapshot.task ? [snapshot.task] : [])]) {
    if (task.id)
      tasks[task.id] = {
        id: task.id,
        workspace: target.workspace,
        session: task.sessionId ?? target.session,
        status: task.status ?? 'running',
        historyThrough: task.historyThrough,
        ...(!isActiveTask(task.status ?? 'running') ? { doneRevision: revision } : {}),
      };
  }

  for (const draft of snapshot.drafts ?? []) {
    if (!draft.taskId || !draft.presentation) continue;
    const task = tasks[draft.taskId];
    if (task)
      tasks[draft.taskId] = { ...task, presentationGroup: presentationGroup(draft.presentation) };
  }
  for (const e of snapshot.activity ?? []) {
    if (!e.taskId) continue;
    const task = tasks[e.taskId];
    if (task && task.doneRevision === undefined) tasks[e.taskId] = observe(task, e);
  }
  trimTasks(tasks);
  return tasks;
}
