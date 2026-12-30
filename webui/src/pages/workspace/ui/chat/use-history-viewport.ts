// Purpose: Coordinate virtual history measurement and reader-position restoration with Astryx follow ownership.
// Pattern: Conversation-owned viewport hook.
// Usage: Chat supplies saved rows; the hook releases its position entry through bounded retention.
// Related: webui/src/pages/workspace/ui/chat/chat.tsx, webui/patches/astryx-chat@0.7.36.patch.

import { useChatLayoutContext } from '@astryxdesign/core/Chat';
import { useVirtualizer } from '@tanstack/react-virtual';
import { useCallback, useLayoutEffect, useMemo } from 'react';
import { type Target, targetKey } from '@/pages/workspace/model/store';
import { toolGroupIdentity, toolIdentity } from '@/pages/workspace/model/timeline/chat-events';
import type { HistoryRowValue } from '@/pages/workspace/model/timeline/history-rows';
import { useFocusedOptions } from '@/pages/workspace/ui/focused-range';

const positions = new Map<string, number>();
export function useHistoryViewport(
  visibleRows: HistoryRowValue[],
  scroller: HTMLDivElement | null,
  target: Target
) {
  const scroll = useChatLayoutContext()?.scroll;
  const keys = useMemo(
    () =>
      visibleRows.map(
        (row, index) =>
          ('item' in row
            ? (row.item.event &&
                (toolGroupIdentity(row.item.event) || toolIdentity(row.item.event))) ||
              row.item.presentation ||
              row.item.sequence
            : row.sequence) ?? index
      ),
    [visibleRows]
  );
  const { options, setFocused: retainFocus } = useFocusedOptions({
    keys,
    getScrollElement: () => scroller,
    estimate: 140,
    overscan: 5,
  });
  const virtual = useVirtualizer(options);
  const setFocused = useCallback(
    (index: number) => retainFocus(index < 0 ? null : (keys[index] ?? null)),
    [retainFocus, keys]
  );

  virtual.shouldAdjustScrollPositionOnItemSizeChange = (item, _delta, instance) => {
    if (scroll?.isFollowing()) return false;
    const offset = instance.scrollOffset ?? 0;
    return !instance.itemSizeCache.has(item.key)
      ? item.start < offset
      : item.end <= offset && instance.scrollDirection !== 'backward';
  };
  useLayoutEffect(() => {
    const element = scroller;
    if (!element) return;
    const saved = positions.get(targetKey(target));
    if (saved !== undefined) {
      scroll?.unlock();
      element.scrollTop = saved;
      if (element.scrollHeight - element.clientHeight - saved < 1)
        scroll?.scrollToBottom({ behavior: 'instant' });
    }
    return () => {
      positions.set(targetKey(target), element.scrollTop);
      if (positions.size > 12) {
        const oldest = positions.keys().next();
        if (!oldest.done) positions.delete(oldest.value);
      }
    };
  }, [target, scroller, scroll]);
  return { virtual, scroll, setFocused };
}
