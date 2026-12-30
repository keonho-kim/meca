// Purpose: Keep presentation identities stable when only draft content changes.
// Pattern: One immutable projection per visible stream or history subscription.
// Usage: LiveOutput and useConversationHistory reuse the previous positions, never the previous bodies.
// Related: webui/src/pages/workspace/model/timeline/live-timeline.ts, webui/src/pages/workspace/model/types.ts.
import type { Draft } from '@/pages/workspace/model/types';

export type DraftPosition = Pick<
  Draft,
  'task' | 'agent' | 'generation' | 'presentation' | 'startSequence'
> & {
  slot: string;
  visible: boolean;
};

export function draftPositions(drafts: Record<string, Draft>, previous: DraftPosition[] = []) {
  let index = 0;
  let changed = false;
  for (const slot in drafts) {
    const draft = drafts[slot];
    const last = previous[index++];
    if (
      !draft ||
      !last ||
      last.slot !== slot ||
      last.task !== draft.task ||
      last.agent !== draft.agent ||
      last.generation !== draft.generation ||
      last.startSequence !== draft.startSequence ||
      last.presentation !== draft.presentation ||
      last.visible !== !!(draft.text || draft.thinking)
    ) {
      changed = true;
      break;
    }
  }
  if (!changed && index === previous.length) return previous;
  return Object.entries(drafts).map(([slot, draft]) => ({
    slot,
    task: draft.task,
    agent: draft.agent,
    generation: draft.generation,
    startSequence: draft.startSequence,
    presentation: draft.presentation,
    visible: !!(draft.text || draft.thinking),
  }));
}
