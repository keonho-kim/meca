// Purpose: Project native tool lifecycle events into Astryx's supported call states.
// Pattern: Deterministic presentation adapter.
// Usage: Saved history and live activity use the same status meanings.
// Related: webui/src/pages/workspace/ui/chat/history-row.tsx, webui/src/pages/workspace/model/timeline/live-timeline.ts.
import type { ChatToolCallStatus } from '@astryxdesign/core/Chat';
import type { EventJson } from '@/shared/api';

export function toolStatus(event: EventJson): ChatToolCallStatus | 'skipped' {
  const phase = event.tool?.phase;
  if (phase === 'TOOL_PHASE_RUNNING') return 'running';
  if (phase === 'TOOL_PHASE_SKIPPED') return 'skipped';
  if (phase === 'TOOL_PHASE_FAILED' || phase === 'TOOL_PHASE_INTERRUPTED') return 'error';
  if (phase === 'TOOL_PHASE_SUCCEEDED') return 'complete';
  return 'pending';
}

function terminalTool(event: EventJson) {
  const status = toolStatus(event);
  return status !== 'running' && status !== 'pending';
}

function toolSequence(value: string | undefined) {
  return value && /^[1-9]\d{0,18}$/.test(value) ? BigInt(value) : undefined;
}

// Compare journal positions only within one session. A reconnect may replay
// the start of a call after its terminal observation has already arrived.
export function advancesTool(previous: EventJson | undefined, event: EventJson) {
  if (!previous) return true;
  if (terminalTool(previous) && !terminalTool(event)) return false;
  if (
    previous.kind !== 'tool_started' &&
    previous.kind !== 'tool_proposed' &&
    event.kind === 'tool_started'
  )
    return false;
  const before = previous.tool?.reference,
    after = event.tool?.reference;
  if (before?.sessionId && before.sessionId === after?.sessionId) {
    const prior = toolSequence(before.sequence),
      next = toolSequence(after.sequence);
    if (prior !== undefined && next !== undefined) return next > prior;
  }
  return !terminalTool(previous);
}
