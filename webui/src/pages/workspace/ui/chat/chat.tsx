// Purpose: Present conversation history and live output while owning reader focus and scroll intent.
// Pattern: Flow-positioned virtual history with independently subscribed live output.
// Usage: App mounts Chat for the selected conversation.
// Related: webui/src/pages/workspace/model/timeline/use-conversation-history.ts, webui/src/pages/workspace/ui/chat/completion-row.tsx,
// webui/src/pages/workspace/ui/chat/live-output.tsx, webui/src/pages/workspace/ui/inspection/conversation-inspector.tsx.

import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { Center } from '@astryxdesign/core/Center';
import { ChatMessageList } from '@astryxdesign/core/Chat';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { VStack } from '@astryxdesign/core/Layout';
import { Skeleton } from '@astryxdesign/core/Skeleton';
import { useQuery } from '@tanstack/react-query';
import { Search } from 'lucide-react';
import { lazy, Suspense, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { useServerSession } from '@/entities/server-session';
import { stateOptions } from '@/pages/workspace/api/queries';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { reached } from '@/pages/workspace/model/stream/history-handoff';
import { activeTask } from '@/pages/workspace/model/stream/task-state';
import type { HistoryJump } from '@/pages/workspace/model/timeline/history-rows';
import { useConversationInspection } from '@/pages/workspace/model/timeline/inspection';
import { useChatPresentationBlocked } from '@/pages/workspace/model/timeline/presentation';
import { useConversationHistory } from '@/pages/workspace/model/timeline/use-conversation-history';
import { CompletionRow } from '@/pages/workspace/ui/chat/completion-row';
import { EmptyChat } from '@/pages/workspace/ui/chat/empty-chat';
import { HistoryWindow } from '@/pages/workspace/ui/chat/history-window';
import { chatWidth } from '@/pages/workspace/ui/chat/layout';
import { LiveOutput } from '@/pages/workspace/ui/chat/live-output';
import { useHistoryViewport } from '@/pages/workspace/ui/chat/use-history-viewport';
import { useVisibleTools } from '@/pages/workspace/ui/chat/use-tool-disclosure';
import { ConversationInspector } from '@/pages/workspace/ui/inspection/conversation-inspector';
import { useLocale } from '@/shared/i18n';

const HistorySearch = lazy(() =>
  import('@/pages/workspace/ui/chat/history-search').then((module) => ({
    default: module.HistorySearch,
  }))
);

export function Chat({
  target,
  scroller,
  searchSlot,
  onEmpty,
  starting,
}: {
  target: Target;
  scroller: HTMLDivElement | null;
  searchSlot: HTMLDivElement | null;
  starting: boolean;
  onEmpty: (empty: boolean) => void;
}) {
  const blocked = useChatPresentationBlocked();
  const connected = useServerSession((state) => state.connected);
  const t = useLocale(),
    previousSize = useRef<number | null>(null),
    latestRequested = useRef(false);
  const taskId = useWorkspaceStore((s) => activeTask(target, s.tasks)?.id);
  const completionThrough = useWorkspaceStore((s) => s.completionThrough);
  const hasActivity = useWorkspaceStore((s) => s.events.length > 0);
  const hasOutput = useWorkspaceStore((s) =>
    Object.values(s.drafts).some((draft) => draft.text || draft.thinking)
  );
  const followedTask = useRef<string | undefined>(undefined);
  const state = useQuery({
    ...stateOptions(target),
    select: ({ swarm, task }) => ({ swarm, error: task?.error }),
  });
  const [searchOpen, setSearchOpen] = useState(false),
    [match, setMatch] = useState<HistoryJump>();
  const searchRequested = useRef(false);
  const inspector = useConversationInspection();
  const {
    history,
    before,
    items,
    tail,
    completion,
    visibleRows,
    windowFull,
    loadEarlier,
    showBefore,
    showLatest,
  } = useConversationHistory(target);
  useVisibleTools(target, scroller, history.data?.pages[0]?.through);
  const { virtual, scroll, setFocused } = useHistoryViewport(visibleRows, scroller, target);
  useLayoutEffect(() => {
    if (items.length > 0 && previousSize.current !== null && scroller) {
      scroller.scrollTop += virtual.getTotalSize() - previousSize.current;
      previousSize.current = null;
    }
  }, [items.length, virtual, scroller]);
  const empty =
    !starting && history.isSuccess && items.length === 0 && !taskId && !hasOutput && !hasActivity;
  useLayoutEffect(() => {
    if (searchRequested.current && history.isSuccess && !history.isFetching) {
      searchRequested.current = false;
      scroll?.unlock();
      const sequence = match?.source.historySequence;
      const selected = visibleRows.findIndex(
        (row) =>
          'item' in row &&
          (row.item.sequence === sequence ||
            row.thinking?.sequence === sequence ||
            row.tools?.some((tool) => tool.sequence === sequence))
      );
      virtual.scrollToIndex(selected < 0 ? Math.max(0, visibleRows.length - 1) : selected, {
        align: 'start',
      });
    }
  }, [history.isSuccess, history.isFetching, virtual, visibleRows, match, scroll]);
  useLayoutEffect(() => onEmpty(empty), [empty, onEmpty]);
  useLayoutEffect(() => {
    if (!taskId || !scroller || before !== '0' || followedTask.current === taskId) return;
    followedTask.current = taskId;
    // A new turn returns to the newest content even after the prior turn was reviewed.
    scroll?.scrollToBottom({ behavior: 'instant' });
  }, [taskId, scroller, before, scroll]);
  useLayoutEffect(() => {
    if (latestRequested.current && before === '0' && !history.isFetching && scroller) {
      scroll?.scrollToBottom({ behavior: 'instant' });
      latestRequested.current = false;
    }
  }, [before, history.isFetching, scroller, scroll]);
  return (
    <Center
      width="100%"
      data-enter="pane"
      onFocusCapture={(event) => {
        if (event.currentTarget.contains(event.target)) scroll?.unlock();
      }}
    >
      <VStack
        width={chatWidth}
        paddingBlock={state.data?.swarm ? 2 : 4}
        gap={state.data?.swarm ? 2 : 5}
        data-testid="chat-content"
        data-slot="transcript"
      >
        {items.length > 0 &&
          searchSlot &&
          createPortal(
            <IconButton
              label={t('searchConversation')}
              tooltip={t('searchConversation')}
              icon={<Icon icon={Search} />}
              variant="ghost"
              onClick={() => {
                scroll?.unlock();
                setSearchOpen(true);
              }}
            />,
            searchSlot
          )}
        {searchOpen && (
          <Suspense fallback={null}>
            <HistorySearch
              target={target}
              close={() => setSearchOpen(false)}
              select={(source) => {
                setMatch((previous) => ({ source, serial: (previous?.serial ?? 0) + 1 }));
                showBefore(String(BigInt(source.historySequence ?? '0') + 1n));
                searchRequested.current = true;
              }}
            />
          </Suspense>
        )}
        {empty && !state.data?.swarm && <EmptyChat />}
        {before !== '0' && (
          <Button
            size="sm"
            label={t('latest')}
            onClick={() => {
              previousSize.current = null;
              latestRequested.current = true;
              showLatest();
            }}
          />
        )}
        {history.hasNextPage && (
          <Button
            label={t('loadMore')}
            isLoading={history.isFetchingNextPage}
            onClick={() => {
              previousSize.current = windowFull ? null : virtual.getTotalSize();
              loadEarlier();
            }}
          />
        )}
        {history.isPending && !starting && (
          <VStack gap={3} aria-label={t('loading')}>
            <Skeleton height={14} />
            <Skeleton height={14} width="80%" index={1} />
          </VStack>
        )}
        {history.error && (
          <Button label={`${t('readError')} · ${t('retry')}`} onClick={() => history.refetch()} />
        )}
        {!empty && (
          <ChatMessageList isStreaming={!!taskId} align="top" gap={0}>
            <HistoryWindow
              rows={visibleRows}
              window={virtual.getVirtualItems()}
              total={virtual.getTotalSize()}
              measure={virtual.measureElement}
              target={target}
              inspect={inspector.actions}
              match={match}
              setFocused={setFocused}
              blocked={blocked && connected}
            />
            {/* Astryx must observe live content growth as part of the message list. */}
            {before === '0' && (taskId || hasOutput || hasActivity) && (
              <LiveOutput target={target} history={tail} inspect={inspector.actions} />
            )}
            {completion &&
              !taskId &&
              !hasOutput &&
              !hasActivity &&
              completionThrough !== null &&
              reached(history.data?.pages[0]?.through, completionThrough) && (
                <CompletionRow completion={completion.completion} />
              )}
          </ChatMessageList>
        )}
        {state.data?.error && <Banner status="error" title={state.data.error} />}
        <ConversationInspector value={inspector.value} close={inspector.close} />
      </VStack>
    </Center>
  );
}
