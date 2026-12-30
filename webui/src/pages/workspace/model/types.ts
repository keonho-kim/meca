// Purpose: Describe workspace-scoped transient state and conversation identities.
// Pattern: Page model contracts.
// Usage: Workspace model slices and presentation use these types.
// Related: webui/src/pages/workspace/model/store.ts.

import type { TaskPhases } from '@/pages/workspace/model/stream/task-phase';
import type { EventJson, HistoryPageJson, SnapshotJson, StatisticsJson } from '@/shared/api';
import type { TextEdit } from '@/shared/lib/utf8';
export type InputEdit = TextEdit & { revision: number };
export type Target = { workspace: string; session: string };
export type Input = { text: string; paths: string[]; files: File[]; revision: number };
export type Queued = Input & { id: string };
export type Draft = {
  presentation?: string;
  startSequence?: string;
  task: string;
  agent: string;
  generation: string;
  text: string;
  thinking: string;
  truncated: boolean;
  doneRevision?: number;
  doneThrough?: string;
};
export type TaskView = {
  phases?: TaskPhases;
  directions?: { preview: string }[];
  presentationGroup?: string;
  historyThrough?: string;
  id: string;
  workspace: string;
  session: string;
  status: string;
  doneRevision?: number;
};
export const targetKey = (t: Target) => `${t.workspace}/${t.session}`;
export const emptyInput = (): Input => ({ text: '', paths: [], files: [], revision: 0 });

export type SettingsTab = 'model' | 'execution' | 'mcp' | 'extensions' | 'general';

export interface WorkspaceState {
  boardHidden?: boolean;
  toolDisclosures?: { owner: string; choices: ReadonlyMap<string, boolean>; after?: bigint };
  completionThrough: string | null;
  replayCursor: string;
  historyRevision: number;
  statistics: StatisticsJson | null;
  selection: Target;
  startingSessions?: ReadonlySet<string>;
  mode: 'chat' | 'files' | 'skills' | 'usage';
  folder: string;
  picker: boolean;
  languageMenu: boolean;
  streamStatus: string;
  removedTarget: Target | null;
  settings: null | { tab: SettingsTab; target: Target };
  inputs: Record<string, Input>;
  queues: Record<string, Queued[]>;
  pausedQueues: Record<string, boolean>;
  drafts: Record<string, Draft>;
  tasks: Record<string, TaskView>;
  events: EventJson[];
  fileDirty: boolean;
  set: (value: Partial<WorkspaceState>) => void;
  patchInput: (target: Target, patch: Partial<Input>, edit?: InputEdit) => boolean;
  enqueue: (target: Target, input: Input) => boolean;
  removeQueue: (target: Target, id: string) => void;
  updateQueue: (target: Target, id: string, text: string) => boolean;
  bootstrap: (target: Target, state: SnapshotJson) => void;
  receive: (events: EventJson[]) => readonly EventJson[];
  acknowledgeHistory: (target: Target, revision: number, page: HistoryPageJson) => void;
}
