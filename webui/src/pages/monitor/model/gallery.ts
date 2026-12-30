// Purpose: Fit as many readable live screens as possible in the available window.
// Pattern: Pure layout calculation with a stable, bounded page of mounted previews.
// Usage: The room measures the space below its toolbar and supplies the number of sources.
// Related: webui/src/pages/monitor/ui/room.tsx.
export function gallery(width: number, height: number, count: number) {
  // Bound decoded frame memory even on large displays. Overflow stays on other pages.
  const across = Math.min(4, Math.max(1, Math.floor(width / 252)));
  const down = Math.min(4, Math.max(1, Math.floor(height / 168)));
  const capacity = across * down;
  const shown = Math.max(1, Math.min(count, capacity));
  let columns = 1;
  let best = -1;
  for (let n = Math.ceil(shown / down); n <= Math.min(shown, across); n++) {
    const rows = Math.ceil(shown / n);
    const edge = Math.min(width / n, (Math.max(0, height / rows - 40) * 16) / 9);
    if (edge > best) {
      best = edge;
      columns = n;
    }
  }
  return { columns, capacity, rows: Math.ceil(shown / columns) };
}
