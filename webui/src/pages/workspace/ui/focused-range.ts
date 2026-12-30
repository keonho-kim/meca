// Purpose: Retain focused, edited and dragged rows by identity during native virtual scrolling.
// Pattern: Synchronous focus admission with React publication and stable virtual keys.
// Usage: Workspace virtualizers share this range owner; each view releases it on unmount.
// Related: webui/src/shared/ui/virtual-window/index.tsx, webui/src/pages/workspace/ui/navigation/session-list.tsx.
import { defaultRangeExtractor, type Range } from '@tanstack/react-virtual';
import { useCallback, useMemo, useRef, useState } from 'react';

type Key = string | number;
const none: readonly Key[] = [];

export function useFocusedOptions({
  keys,
  pinned = none,
  getScrollElement,
  estimate,
  overscan,
}: {
  keys: readonly Key[];
  pinned?: readonly Key[];
  getScrollElement: () => HTMLDivElement | null;
  estimate: number;
  overscan: number;
}) {
  const current = useRef<Key | null>(null);
  const [published, publish] = useState<Key | null>(null);
  const setFocused = useCallback((key: Key | null) => {
    if (current.current === key) return;
    // WebKit can deliver scrolling before React commits the focus event.
    current.current = key;
    publish(key);
  }, []);
  // Reindex only when row identities or pins change, not on every scroll frame.
  const retained = useMemo(() => pinned.map((key) => keys.indexOf(key)), [keys, pinned]);
  const focused = useMemo(
    () => (published === null ? -1 : keys.indexOf(published)),
    [keys, published]
  );
  const rangeExtractor = useCallback(
    (range: Range) => {
      const values = defaultRangeExtractor(range);
      const visible = values.length;
      const key = current.current;
      const index = key === published ? focused : key === null ? -1 : keys.indexOf(key);
      if (index >= 0 && index < range.count && !values.includes(index)) values.push(index);
      for (const row of retained)
        if (row >= 0 && row < range.count && !values.includes(row)) values.push(row);
      return values.length === visible ? values : values.sort((a, b) => a - b);
    },
    [keys, focused, published, retained]
  );
  const getItemKey = useCallback((index: number) => keys[index] ?? index, [keys]);
  // Keep useVirtualizer at its React call site. Its instance has stable
  // identity while the visible window changes independently on scroll.
  const options = {
    count: keys.length,
    getScrollElement,
    estimateSize: () => estimate,
    overscan,
    getItemKey,
    rangeExtractor,
  };
  return { options, setFocused };
}
