// Purpose: Verify the concurrent activity seen by one conversation.
// Pattern: Public store behavior.
// Usage: bun test src/pages/workspace/model/task-phase.test.ts.
// Related: webui/src/pages/workspace/model/stream/task-phase.ts.
import { expect, test } from 'bun:test';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { currentPhase } from '@/pages/workspace/model/stream/task-phase';

test('tool input and peer compaction settle independently', () => {
  const store = useWorkspaceStore;
  const before = store.getState();
  try {
    store.setState(
      { ...store.getInitialState(), selection: { workspace: 'w', session: 's' } },
      true
    );
    function receive(kind: string, agent = '') {
      store.getState().receive([{ kind, agent, workspaceId: 'w', sessionId: 's', taskId: 't' }]);
      return currentPhase(store.getState().tasks.t);
    }
    receive('request_started');
    expect(receive('tool_input_started', 'a')).toBe('preparingTool');
    expect(receive('compaction_started', 'b')).toBe('compacting');
    expect(receive('usage', 'b')).toBe('compacting');
    expect(receive('compaction_finished', 'b')).toBe('preparingTool');
    expect(receive('compaction_finished', 'a')).toBe('preparingTool');
    expect(receive('usage', 'a')).toBeUndefined();
    receive('compaction_started', 'a');
    expect(receive('team_notice', 'a')).toBeUndefined();
    receive('tool_input_started', 'a');
    expect(receive('request_finished')).toBeUndefined();
  } finally {
    store.setState(before, true);
  }
});
