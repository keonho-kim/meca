// Purpose: Give streamed events and their workspace store one consistent identity.
// Pattern: Independent model-state fixtures.
// Usage: Projection, history handoff and reconnect tests start with an empty selection.
// Related: webui/src/pages/workspace/model/stream/stream-projection.ts.
import { useWorkspaceStore } from '@/pages/workspace/model/store';

export const target = { workspace: 'w', session: 's' } as const;
export const taskEvent = {
  workspaceId: target.workspace,
  sessionId: target.session,
  taskId: 't',
} as const;
export const streamState = () => ({
  ...useWorkspaceStore.getInitialState(),
  selection: { ...target },
});
