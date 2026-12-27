// Purpose: Project the current state of each Swarm assignment.
// Pattern: Status and label mapping.
// Usage: The primary board presents the same rows with distinct labels.
// Related: webui/src/pages/workspace/ui/chat/swarm-board.tsx, webui/src/pages/workspace/api/execution-state.ts.
import type { AssignmentState, SnapshotJson } from '@/shared/api';
export const states = {
  running: ['running', 'accent'],
  queued: ['swarmQueued', 'neutral'],
  completed: ['swarmCompleted', 'success'],
  failed: ['failed', 'error'],
  blocked: ['swarmBlocked', 'warning'],
  suspended: ['swarmSuspended', 'neutral'],
  cancelled: ['swarmCancelled', 'neutral'],
} as const satisfies Record<AssignmentState, readonly [string, string]>;

export const phases = {
  model: 'swarmModel',
  quiet: 'swarmQuiet',
  waiting: 'swarmWaiting',
  workspace: 'swarmWorkspace',
  capacity: 'swarmCapacity',
  compacting: 'swarmCompacting',
  dependency: 'swarmDependency',
  memory: 'swarmMemory',
} as const;

export type Job = NonNullable<SnapshotJson['assignments']>[number];

export type Entry = { row: Job; slot: number; time: string };

// Legacy snapshots without a durable key still use the displayed row number.
export function taskNumber({ row, slot }: Entry) {
  return row.id?.startsWith('task/') ? row.id.slice(5) : String(slot + 1);
}
