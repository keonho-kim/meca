// Purpose: Merge saved and streaming rows for active requests without changing their display positions.
// Pattern: Fine-grained live presentation subscriber.
// Usage: Chat mounts this for its selected conversation.
// Related: webui/src/pages/workspace/model/stream/stream-projection.ts, webui/src/pages/workspace/model/timeline/inspection.ts, webui/src/pages/workspace/model/timeline/live-timeline.ts.

import { VStack } from '@astryxdesign/core/Layout';
import { Selector } from '@astryxdesign/core/Selector';
import { useMemo, useState, useSyncExternalStore } from 'react';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { draftPositions } from '@/pages/workspace/model/stream/draft-positions';
import { historyMessage, orderedRows } from '@/pages/workspace/model/timeline/history-rows';
import type { InspectionActions } from '@/pages/workspace/model/timeline/inspection';
import { liveTimeline } from '@/pages/workspace/model/timeline/live-timeline';
import { useChatPresentationBlocked } from '@/pages/workspace/model/timeline/presentation';
import { HistoryRow } from '@/pages/workspace/ui/chat/history-row';
import type { HistoryItemJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
export function LiveOutput({
  target,
  history,
  inspect,
}: {
  target: Target;
  history: HistoryItemJson[];
  inspect: InspectionActions;
}) {
  const t = useLocale();
  const blocked = useChatPresentationBlocked();
  const visible = useVisibleOutput(blocked);
  const { drafts, events } = visible;
  const [agent, setAgent] = useState('');
  const selected = useWorkspaceStore((s) => s.selection);
  const streaming = useWorkspaceStore((s) => s.streamStatus === 'connected');
  const sources =
    selected.workspace === target.workspace && selected.session === target.session
      ? visible.positions
      : [];
  const agents = [...new Set(sources.map((value) => value.agent).filter(Boolean))];
  if (agent && !agents.includes(agent)) setAgent('');
  const savedRows = useMemo(() => orderedRows(history), [history]);
  const timeline = useMemo(
    () =>
      liveTimeline(
        sources,
        events.filter(
          (event) => event.workspaceId === target.workspace && event.sessionId === target.session
        ),
        history,
        Object.keys(visible.tasks),
        savedRows
      ),
    [sources, events, history, target, visible.tasks, savedRows]
  );
  if (!sources.length && !events.length) return null;
  return (
    <VStack
      width="100%"
      data-testid="live-output"
      data-slot="transcript"
      gap={8}
      paddingBlockStart={8}
    >
      {agents.length > 1 && (
        <Selector
          label={t('agent')}
          value={agent}
          onChange={setAgent}
          options={[
            { value: '', label: t('allAgents') },
            ...agents.map((value) => ({ value, label: value })),
          ]}
        />
      )}
      {timeline.map((entry) => {
        if (entry.kind === 'draft') {
          const d = drafts[entry.draft.slot];
          if (!d) return null;
          if (agent && d.agent !== agent) return null;
          return (
            <HistoryRow
              key={entry.key}
              target={target}
              inspect={inspect}
              streaming={!blocked && streaming && d.doneRevision === undefined}
              item={{
                presentation: d.presentation,
                role: 'assistant',
                text: d.text,
                event: { kind: 'assistant_delta', agent: d.agent },
              }}
              thinking={
                d.thinking
                  ? {
                      event: {
                        kind: 'thinking',
                        agent: d.agent,
                        message: { role: 'assistant', thinking: d.thinking },
                      },
                    }
                  : undefined
              }
            />
          );
        }
        if (entry.kind === 'history') {
          const row = entry.row;
          if ('completion' in row) return null; // Completion is released by Chat after durable handoff.
          if (agent && row.item.role !== 'user' && row.item.event?.agent !== agent) return null;
          return <HistoryRow key={entry.key} target={target} inspect={inspect} {...row} />;
        }
        const event = entry.events[0];
        if (!event || (agent && event.message?.role !== 'user' && event.agent !== agent))
          return null;
        const values = entry.events.map((event) =>
          historyMessage({
            sequence: event.historySequence,
            presentation: event.presentation,
            event,
            truncated: event.truncated,
          })
        );
        const first = values[0];
        if (!first) return null;
        return (
          <HistoryRow
            key={entry.key}
            target={target}
            item={first}
            tools={event.tool ? values : undefined}
            saved={false}
            inspect={inspect}
          />
        );
      })}
    </VStack>
  );
}

// Keep one immutable projection while covered. The canonical store continues
// processing completion and queues; no copied transcript is retained.
function useVisibleOutput(blocked: boolean) {
  const [owner] = useState(() => {
    const initial = useWorkspaceStore.getState();
    let previous = {
      drafts: initial.drafts,
      events: initial.events,
      tasks: initial.tasks,
      positions: draftPositions(initial.drafts),
    };
    return {
      read: (paused: boolean) => {
        const next = useWorkspaceStore.getState();
        if (
          (!paused || (!Object.keys(next.drafts).length && !next.events.length)) &&
          (next.drafts !== previous.drafts ||
            next.events !== previous.events ||
            next.tasks !== previous.tasks)
        )
          previous = {
            drafts: next.drafts,
            events: next.events,
            tasks: next.tasks,
            positions: draftPositions(next.drafts, previous.positions),
          };
        return previous;
      },
    };
  });
  return useSyncExternalStore(useWorkspaceStore.subscribe, () => owner.read(blocked));
}
