// Purpose: Track transient work per participant without retaining tool arguments.
// Pattern: Immutable event reduction shared by live and reconnect paths.
// Usage: Task state owns the phases; the chat selects a single current label.
// Related: webui/src/pages/workspace/model/stream/stream-projection.ts, internal/commands/server/activity.go.
import type { TaskView } from '@/pages/workspace/model/types';
import type { EventJson } from '@/shared/api';

type Phase = 'compacting' | 'preparingTool' | 'executingTool';
export type TaskPhases = ReadonlyMap<string, Phase>;

export function withPhase(task: TaskView, e: EventJson): TaskView {
  const actor = e.agent ?? '';
  const old = task.phases?.get(actor);
  let next: Phase | undefined;
  switch (e.kind) {
    case 'compaction_started':
      next = 'compacting';
      break;
    case 'team_notice':
      // Membership boundaries retire only this participant's stale activity.
      break;
    case 'compaction':
    case 'compaction_finished':
      if (old !== 'compacting') return task;
      break;
    case 'tool_input_started':
      next = 'preparingTool';
      break;
    case 'tool_started':
      if (e.tool?.name !== 'codemode') return task;
      next = 'executingTool';
      break;
    case 'tool_succeeded':
    case 'tool_failed':
    case 'tool_interrupted':
    case 'tool_skipped':
      if (e.tool?.name !== 'codemode' || old === 'compacting') return task;
      break;
    case 'generation_finished':
    case 'usage':
    case 'retry':
    case 'draft_reset':
      if (old !== 'preparingTool') return task;
      break;
    default:
      return task;
  }
  if (old === next) return task;
  const phases = new Map(task.phases);
  if (next) phases.set(actor, next);
  else phases.delete(actor);
  return { ...task, phases: phases.size ? phases : undefined };
}

export function currentPhase(task?: TaskView) {
  if (!task?.phases) return;
  let phase: Phase | undefined;
  for (const entry of task.phases.values()) {
    if (entry === 'compacting') return entry;
    if (!phase || entry === 'preparingTool') phase = entry;
  }
  return phase;
}
