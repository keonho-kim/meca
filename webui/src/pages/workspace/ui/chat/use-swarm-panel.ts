// Purpose: Separate Swarm board visibility and keyboard focus from execution mode.
// Pattern: Conversation-local view preference with a scoped keyboard adapter.
// Usage: WorkspacePage provides the toolbar action and preserves the mounted board.
// Related: webui/src/pages/workspace/ui/chat/swarm-board.tsx, webui/src/pages/workspace/ui/workspace-page.tsx.
import { useCallback, useEffect, useLayoutEffect, useRef } from 'react';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { chatPresentationBlocked } from '@/pages/workspace/model/timeline/presentation';

function focusComposer() {
  document
    .querySelector<HTMLElement>('[data-testid="composer"] [contenteditable="true"]')
    ?.focus({ preventScroll: true });
}

const listScope = '[data-slot="swarm-log"],[data-slot="swarm-roster"]';
const rowSelector = 'button:not(:disabled),[role="button"]:not([aria-disabled="true"])';

// Resolve the current rows only on navigation. A board update must not
// move keyboard focus or steal scrolling from the parent conversation.
function moveInList(e: KeyboardEvent, active: Element) {
  const list = active.closest(listScope);
  if (!list || !(active instanceof HTMLElement)) return;
  const rows = Array.from(list.querySelectorAll<HTMLElement>(rowSelector));
  const index = rows.indexOf(active);
  if (index < 0) return;
  e.preventDefault();
  const next =
    e.key === 'Home'
      ? 0
      : e.key === 'End'
        ? rows.length - 1
        : index + (e.key === 'ArrowDown' ? 1 : -1);
  const row = rows[next];
  row?.focus({ preventScroll: true });
  row?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
}

export function useSwarmPanel(enabled: boolean) {
  const hidden = useWorkspaceStore((s) => s.boardHidden);
  const visible = enabled && !hidden;
  const enter = useRef(false);
  const board = useRef<HTMLDivElement>(null);
  const toggle = useCallback(() => {
    if (board.current?.contains(document.activeElement)) focusComposer();
    useWorkspaceStore.setState({ boardHidden: !hidden });
  }, [hidden]);
  const focusBoard = useCallback(() => {
    const panel = board.current;
    if (!panel) return;
    const list = panel.querySelector<HTMLElement>('[data-slot="swarm-log"]');
    const bounds = list?.getBoundingClientRect();
    const rows = list?.querySelectorAll<HTMLElement>(rowSelector);
    const row =
      rows &&
      bounds &&
      Array.from(rows).find((el) => {
        const box = el.getBoundingClientRect();
        return box.bottom > bounds.top && box.top < bounds.bottom;
      });
    (row ?? panel).focus({ preventScroll: true });
  }, []);
  useLayoutEffect(() => {
    if (visible && enter.current) {
      enter.current = false;
      focusBoard();
    }
  }, [visible, focusBoard]);
  useEffect(() => {
    if (!enabled) return;
    function keydown(e: KeyboardEvent) {
      const active = document.activeElement;
      const inside = active && board.current?.contains(active);
      if (
        e.key !== 'F2' &&
        e.key !== 'F3' &&
        !(inside && ['ArrowUp', 'ArrowDown', 'Home', 'End', 'Escape'].includes(e.key))
      )
        return;
      if (
        e.defaultPrevented ||
        e.isComposing ||
        e.keyCode === 229 ||
        e.ctrlKey ||
        e.metaKey ||
        e.shiftKey ||
        e.altKey ||
        chatPresentationBlocked()
      )
        return;
      if (inside && e.key !== 'F2' && e.key !== 'F3' && e.key !== 'Escape') {
        moveInList(e, active);
        return;
      }
      e.preventDefault();
      if (e.repeat) return;
      if (e.key === 'F2') toggle();
      else if (!visible) {
        enter.current = true;
        toggle();
      } else if (inside) focusComposer();
      else focusBoard();
    }
    window.addEventListener('keydown', keydown);
    return () => window.removeEventListener('keydown', keydown);
  }, [enabled, visible, toggle, focusBoard]);
  return { board, visible, toggle };
}
