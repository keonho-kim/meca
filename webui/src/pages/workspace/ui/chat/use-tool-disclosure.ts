// Purpose: Remember explicit tool choices across the live-to-history handoff.
// Pattern: Conversation-scoped overrides and a sequence watermark for later calls.
// Usage: Chat binds Ctrl+O. Tool rows subscribe to their own disclosure state.
// Related: webui/src/pages/workspace/ui/chat/tool-call.tsx, webui/src/pages/workspace/model/types.ts.
import { useEffect, useId } from 'react';
import { type Target, targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';
import { toolGroupIdentity, toolIdentity } from '@/pages/workspace/model/timeline/chat-events';
import { chatPresentationBlocked } from '@/pages/workspace/model/timeline/presentation';

export function useDisclosure(target: Target, key?: string, sequence?: string, top = true) {
  const owner = targetKey(target);
  const fallback = useId();
  const id = key ?? fallback;
  const open = useWorkspaceStore(({ toolDisclosures: d }) => {
    if (d?.owner !== owner) return false;
    return (
      d.choices.get(id) ??
      (top &&
        d.after !== undefined &&
        (!sequence || sequence === '0' || BigInt(sequence) > d.after))
    );
  });
  const setOpen = (value: boolean) =>
    useWorkspaceStore.setState(({ toolDisclosures: d }) => {
      const previous = d?.owner === owner ? d : undefined;
      const choices = new Map(previous?.choices);
      choices.set(id, value);
      return { toolDisclosures: { ...previous, owner, choices } };
    });
  return { open, setOpen, id };
}

export function useVisibleTools(target: Target, scroller: HTMLElement | null, through?: string) {
  const owner = targetKey(target);
  useEffect(() => {
    if (!scroller) return;
    const keydown = (event: KeyboardEvent) => {
      if (
        !event.ctrlKey ||
        event.shiftKey ||
        event.altKey ||
        event.metaKey ||
        event.key.toLowerCase() !== 'o' ||
        event.defaultPrevented ||
        event.isComposing ||
        event.keyCode === 229 ||
        chatPresentationBlocked()
      )
        return;
      const { toolDisclosures: d, events } = useWorkspaceStore.getState();
      const previous = d?.owner === owner ? d : undefined;
      const opening = previous?.after === undefined;
      const items = scroller.querySelectorAll<HTMLElement>('[data-command-key]');
      if (!items.length && opening) return;
      event.preventDefault();
      if (event.repeat) return;
      // Read layout once before any expansion can displace a neighboring trigger.
      const bounds = scroller.getBoundingClientRect();
      const choices = new Map(previous?.choices);
      // Live calls may not yet have a durable sequence. Pin their current
      // state before enabling follow, including rows outside the viewport.
      if (opening)
        for (const e of events) {
          const key = toolGroupIdentity(e) ?? toolIdentity(e);
          if (key && !choices.has(key)) choices.set(key, false);
        }
      for (const item of items) {
        const id = item.dataset.commandKey;
        const box = item.querySelector(':scope > button')?.getBoundingClientRect();
        if (!id || !box?.height) continue;
        if (
          box.bottom > Math.max(0, bounds.top) &&
          box.top < Math.min(window.innerHeight, bounds.bottom)
        )
          choices.set(id, opening);
      }
      useWorkspaceStore.setState({
        toolDisclosures: { owner, choices, after: opening ? BigInt(through ?? '0') : undefined },
      });
    };
    window.addEventListener('keydown', keydown);
    return () => window.removeEventListener('keydown', keydown);
  }, [owner, scroller, through]);
}
