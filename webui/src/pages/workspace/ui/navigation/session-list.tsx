// Purpose: Render a bounded visible window of project conversations with native Astryx actions.
// Pattern: Virtualized presentation list.
// Usage: WorkspaceSessions supplies one bounded cursor window and scoped navigation callbacks.
// Related: webui/src/pages/workspace/ui/navigation/workspace-sessions.tsx.

import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { SideNavItem, useSideNavCollapse } from '@astryxdesign/core/SideNav';
import { StatusDot } from '@astryxdesign/core/StatusDot';
import { Text } from '@astryxdesign/core/Text';
import { Tooltip } from '@astryxdesign/core/Tooltip';
import { useVirtualizer } from '@tanstack/react-virtual';
import { MessageSquare, Trash2 } from 'lucide-react';
import { memo, useCallback, useEffect, useMemo, useRef } from 'react';
import type { Target } from '@/pages/workspace/model/store';
import { useFocusedRange } from '@/pages/workspace/ui/focused-range';
import type { SessionJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
import { VirtualWindow } from '@/shared/ui/virtual-window';

export const SessionList = memo(function SessionList({
  items,
  workspace,
  target,
  running,
  navigate,
  remove,
}: {
  items: SessionJson[];
  workspace: string;
  target: Target;
  running: Set<string>;
  navigate: (target: Target) => void;
  remove: (session: SessionJson) => void;
}) {
  const t = useLocale(),
    scroller = useRef<HTMLDivElement>(null),
    selected = useRef('');
  const locale = useAstryxLocale();
  const dates = useMemo(
    () => new Intl.DateTimeFormat(locale, { month: 'numeric', day: 'numeric' }),
    [locale]
  );
  const clock = useMemo(
    () => new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }),
    [locale]
  );
  const keys = useMemo(() => items.map((value, index) => value.id ?? index), [items]);
  const { rangeExtractor, setFocused } = useFocusedRange(keys);
  const getItemKey = useCallback((index: number) => keys[index] ?? index, [keys]);
  const virtual = useVirtualizer({
    count: items.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => 40,
    overscan: 3,
    getItemKey,
    rangeExtractor,
  });
  useEffect(() => {
    if (selected.current === target.session) return;
    const index = items.findIndex((item) => item.id === target.session);
    if (index < 0) return;
    selected.current = target.session;
    virtual.scrollToIndex(index, { align: 'auto' });
  }, [items, target.session, virtual]);
  return (
    <VStack
      ref={scroller}
      role="group"
      aria-label={t('conversations')}
      tabIndex={0}
      height={`min(45vh, ${virtual.getTotalSize()}px)`}
      isScrollable
      onBlurCapture={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) setFocused(null);
      }}
    >
      <VStack gap={0}>
        <VirtualWindow window={virtual.getVirtualItems()} total={virtual.getTotalSize()}>
          {(row) => {
            const session = items[row.index];
            if (!session) return null;
            return (
              <VStack
                key={row.key}
                data-index={row.index}
                ref={virtual.measureElement}
                onFocusCapture={() => setFocused(keys[row.index] ?? null)}
              >
                <SessionRow
                  timestamp={sessionTime(session.updated, dates, clock)}
                  session={session}
                  workspace={workspace}
                  target={target}
                  running={running.has(session.id ?? '')}
                  navigate={navigate}
                  remove={remove}
                />
              </VStack>
            );
          }}
        </VirtualWindow>
      </VStack>
    </VStack>
  );
});

function sessionTime(
  iso: string | undefined,
  dates: Intl.DateTimeFormat,
  clock: Intl.DateTimeFormat
) {
  if (!iso) return '';
  const at = new Date(iso);
  if (!Number.isFinite(at.valueOf())) return '';
  return (at.toDateString() === new Date().toDateString() ? clock : dates).format(at);
}

function SessionRow({
  timestamp,
  session,
  workspace,
  target,
  running,
  navigate,
  remove,
}: {
  timestamp: string;
  session: SessionJson;
  workspace: string;
  target: Target;
  running: boolean;
  navigate: (target: Target) => void;
  remove: (session: SessionJson) => void;
}) {
  const t = useLocale(),
    label = session.summary || t('untitled');
  const labelRef = useRef<HTMLElement>(null);
  const rail = useSideNavCollapse();
  return (
    <>
      <SideNavItem
        ref={labelRef}
        label={label}
        aria-label={`${t('openConversation')}: ${label}`}
        data-testid="session-row"
        icon={<Icon icon={MessageSquare} size="xsm" />}
        isSelected={target.workspace === workspace && target.session === session.id}
        href={`/ui/w/${encodeURIComponent(workspace)}/c/${encodeURIComponent(session.id ?? '')}`}
        onClick={(event) => {
          if (
            event.button !== 0 ||
            event.metaKey ||
            event.ctrlKey ||
            event.shiftKey ||
            event.altKey
          )
            return;
          event.preventDefault();
          navigate({ workspace, session: session.id ?? '' });
        }}
        endContent={
          session.runningTaskId || running ? (
            <StatusDot variant="accent" label={t('running')} isPulsing />
          ) : timestamp ? (
            <Text type="supporting" color="secondary" data-slot="session-time">
              {timestamp}
            </Text>
          ) : undefined
        }
        actions={
          <HStack gap={1}>
            <IconButton
              label={t('deleteChat')}
              size="sm"
              variant="ghost"
              icon={<Icon icon={Trash2} size="xsm" />}
              onClick={() => remove(session)}
            />
          </HStack>
        }
      />
      <Tooltip anchorRef={labelRef} content={label} isEnabled={!rail.isCollapsed} />
    </>
  );
}
