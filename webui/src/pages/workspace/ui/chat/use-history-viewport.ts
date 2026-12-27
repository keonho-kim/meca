// Purpose: Coordinate virtual history measurement and reader-position restoration with Astryx follow ownership.
// Pattern: Conversation-owned viewport hook.
// Usage: Chat supplies saved rows; the hook releases its position entry through bounded retention.
// Related: webui/src/pages/workspace/ui/chat/chat.tsx, webui/patches/astryx-chat@0.7.36.patch.
import { useChatLayoutContext } from '@astryxdesign/core/Chat';
import { useVirtualizer } from '@tanstack/react-virtual';
import { useCallback, useLayoutEffect, useMemo } from 'react';
import { toolGroupIdentity, toolIdentity } from '@/pages/workspace/model/chat-events';
import type { HistoryRowValue } from '@/pages/workspace/model/history-rows';
import { type Target, targetKey } from '@/pages/workspace/model/store';
import { useFocusedRange } from '@/pages/workspace/ui/focused-range';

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
  const { rangeExtractor, setFocused: retainFocus } = useFocusedRange(keys);
  const setFocused = useCallback(
    (index: number) => retainFocus(index < 0 ? null : (keys[index] ?? null)),
    [retainFocus, keys]
  );
  const getItemKey = useCallback((index: number) => keys[index] ?? index, [keys]);
  const virtual = useVirtualizer({
    count: visibleRows.length,
    getScrollElement: () => scroller,
    estimateSize: () => 140,
    overscan: 5,
    getItemKey,
    rangeExtractor,
  });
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
