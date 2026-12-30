// Purpose: Freeze covered history rendering while preserving focused virtual rows and measured gaps.
// Pattern: Memoized presentation window over the chat-owned virtualizer.
// Usage: Chat continues history acknowledgement and control processing while this view is covered.
// Related: webui/src/pages/workspace/ui/chat/chat.tsx, webui/src/pages/workspace/model/timeline/presentation.ts.

import { VStack } from '@astryxdesign/core/Layout';
import type { VirtualItem } from '@tanstack/react-virtual';
import { memo } from 'react';
import type { Target } from '@/pages/workspace/model/store';
import type { HistoryJump, HistoryRowValue } from '@/pages/workspace/model/timeline/history-rows';
import type { InspectionActions } from '@/pages/workspace/model/timeline/inspection';
import { CompletionRow } from '@/pages/workspace/ui/chat/completion-row';
import { HistoryRow } from '@/pages/workspace/ui/chat/history-row';
import { VirtualWindow } from '@/shared/ui/virtual-window';

type Props = {
  rows: HistoryRowValue[];
  window: VirtualItem[];
  total: number;
  measure: (element: Element | null) => void;
  target: Target;
  inspect: InspectionActions;
  match?: HistoryJump;
  setFocused: (index: number) => void;
  blocked: boolean;
};
export const HistoryWindow = memo(
  function HistoryWindow({
    rows,
    window,
    total,
    measure,
    target,
    inspect,
    match,
    setFocused,
  }: Props) {
    return (
      <VStack
        width="100%"
        gap={0}
        data-testid="history-rows"
        onBlurCapture={(event) => {
          if (!event.currentTarget.contains(event.relatedTarget)) setFocused(-1);
        }}
      >
        <VirtualWindow window={window} total={total}>
          {(row) => {
            const value = rows[row.index];
            if (!value) return null;
            return (
              <VStack
                onFocusCapture={() => setFocused(row.index)}
                data-testid="history-row"
                data-message-role={
                  'item' in value && value.item.role === 'user' ? 'user' : 'assistant'
                }
                paddingBlockEnd={8}
                data-index={row.index}
                ref={measure}
              >
                {'completion' in value ? (
                  <CompletionRow completion={value.completion} />
                ) : (
                  <HistoryRow
                    item={value.item}
                    thinking={value.thinking}
                    tools={value.tools}
                    target={target}
                    inspect={inspect}
                    match={match}
                  />
                )}
              </VStack>
            );
          }}
        </VirtualWindow>
      </VStack>
    );
  },
  (previous, next) => next.blocked && previous.target === next.target
);
