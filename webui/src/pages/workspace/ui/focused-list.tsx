// Purpose: Keep focus and pinned rows mounted in virtualized workspace lists.
// Pattern: Controlled list with independent scroll ownership and no row wrapper.
// Usage: Queue and skill views provide stable item IDs and render their own actions.
// Related: webui/src/pages/workspace/ui/focused-range.ts, webui/src/shared/ui/virtual-window/index.tsx.
import { VStack } from '@astryxdesign/core/Layout';
import { List } from '@astryxdesign/core/List';
import { useVirtualizer } from '@tanstack/react-virtual';
import { type ReactNode, useCallback, useMemo, useRef } from 'react';
import { useFocusedRange } from '@/pages/workspace/ui/focused-range';
import { VirtualWindow } from '@/shared/ui/virtual-window';

type RowProps = {
  ref: (node: Element | null) => void;
  'data-index': number;
  onFocusCapture: () => void;
};

export function FocusedList<T extends { id?: string }>({
  items,
  estimate,
  pinned,
  maxHeight,
  children,
}: {
  items: readonly T[];
  estimate: number;
  pinned?: string;
  maxHeight?: string;
  children: (item: T, row: RowProps) => ReactNode;
}) {
  const scroller = useRef<HTMLDivElement>(null);
  const keys = useMemo(() => items.map((item, index) => item.id ?? index), [items]);
  const retained = useMemo(() => (pinned ? [pinned] : []), [pinned]);
  const { rangeExtractor, setFocused } = useFocusedRange(keys, retained);
  const getItemKey = useCallback((index: number) => keys[index] ?? index, [keys]);
  const virtual = useVirtualizer({
    count: items.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => estimate,
    overscan: 2,
    getItemKey,
    rangeExtractor,
  });
  const total = virtual.getTotalSize();
  return (
    <VStack
      ref={scroller}
      height={maxHeight ? `min(${maxHeight}, ${total}px)` : items.length ? '100%' : 0}
      minHeight={0}
      isScrollable
    >
      <List
        data-virtual-list
        onBlurCapture={(event) => {
          if (!event.currentTarget.contains(event.relatedTarget)) setFocused(null);
        }}
      >
        <VirtualWindow window={virtual.getVirtualItems()} total={total} spacerAs="li">
          {({ index }) => {
            const item = items[index];
            return (
              item &&
              children(item, {
                ref: virtual.measureElement,
                'data-index': index,
                onFocusCapture: () => setFocused(keys[index] ?? null),
              })
            );
          }}
        </VirtualWindow>
      </List>
    </VStack>
  );
}
