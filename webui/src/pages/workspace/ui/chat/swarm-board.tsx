// Purpose: Show the Swarm overview, assignment roster and observed activity above the conversation.
// Pattern: Session snapshot with bounded, view-local selection history.
// Usage: WorkspacePage mounts the board for Swarm conversations.
// Related: webui/src/pages/workspace/model/stream/swarm.ts, webui/src/pages/workspace/ui/workspace-page.tsx.

import { Button } from '@astryxdesign/core/Button';
import { useMediaQuery } from '@astryxdesign/core/hooks';
import { Icon } from '@astryxdesign/core/Icon';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { List, ListItem } from '@astryxdesign/core/List';
import { ProgressBar } from '@astryxdesign/core/ProgressBar';
import { ScrollableArea } from '@astryxdesign/core/ScrollableArea';
import { Text } from '@astryxdesign/core/Text';
import { useQuery } from '@tanstack/react-query';
import { ChevronDown, ChevronRight, ChevronUp, Network } from 'lucide-react';
import { type Ref, useState } from 'react';
import { stateOptions } from '@/pages/workspace/api/queries';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { type Entry, type Job, taskNumber } from '@/pages/workspace/model/stream/swarm';
import { activeTask } from '@/pages/workspace/model/stream/task-state';
import { chatWidth } from '@/pages/workspace/ui/chat/layout';
import {
  activityText,
  BoardPreview,
  BoardRow,
  preview,
  SwarmLog,
  stateLabel,
} from '@/pages/workspace/ui/chat/swarm-log';
import { useLocale } from '@/shared/i18n';
import { MarkdownText } from '@/shared/ui/markdown';

export default function SwarmBoard({ target, ref }: { target: Target; ref: Ref<HTMLDivElement> }) {
  const t = useLocale();
  const narrow = useMediaQuery('(max-width: 980px)');
  const { data: jobs } = useQuery({
    ...stateOptions(target),
    enabled: false,
    select: (state) => state.assignments,
  });
  const active = useWorkspaceStore((s) => !!activeTask(target, s.tasks));
  const total = jobs?.length ?? 0;
  let completed = 0,
    running = 0,
    suspended = 0,
    cancelled = 0,
    queued = 0;
  for (const job of jobs ?? []) {
    if (job.status === 'completed') completed++;
    else if (job.status === 'suspended') suspended++;
    else if (job.status === 'cancelled') cancelled++;
    else if (job.status === 'running') running++;
    else if (job.status === 'queued') queued++;
  }
  const incomplete = total - running - queued - completed - suspended - cancelled;
  const summary = total
    ? [
        `${String(completed)}/${String(total)} ${t('swarmCompleted')}`,
        active && !running && !queued ? t('swarmReviewing') : '',
        running ? `${t('running')} ${String(running)}` : '',
        queued ? `${t('swarmQueued')} ${String(queued)}` : '',
        suspended ? `${t('swarmSuspended')} ${String(suspended)}` : '',
        cancelled ? `${t('swarmCancelled')} ${String(cancelled)}` : '',
        incomplete ? `${t('swarmIncomplete')} ${String(incomplete)}` : '',
      ]
        .filter(Boolean)
        .join(' · ')
    : t(active ? 'swarmAssigning' : 'swarmReady');
  return (
    <VStack
      data-slot="swarm-frame"
      width={narrow ? '100%' : chatWidth}
      paddingInline={narrow ? 3 : 4}
      paddingBlockStart={3}
      paddingBlockEnd={narrow ? 2 : 4}
      gap={0}
    >
      <VStack
        ref={ref}
        tabIndex={-1}
        data-surface="swarm"
        data-testid="swarm-status"
        role="region"
        paddingInline={narrow ? 3 : 5}
        paddingBlockEnd={3}
        aria-label={t('swarmBoard')}
        gap={0}
      >
        <HStack data-slot="swarm-summary" paddingBlock={3} align="center" gap={2} wrap="wrap">
          <Icon icon={Network} size="sm" />
          <Text type="label" weight="semibold">
            {t('swarmBoard')}
          </Text>
          {total > 0 && !narrow && (
            <VStack width="7rem">
              <ProgressBar
                label={t('swarmCompleted')}
                value={completed}
                max={total}
                variant={incomplete ? 'warning' : completed === total ? 'success' : 'accent'}
                isLabelHidden
              />
            </VStack>
          )}
          <Text type="supporting" hasTabularNumbers color="secondary" role="status">
            {summary}
          </Text>
        </HStack>
        {jobs?.length ? (
          <Activity key={jobs[0]?.id} jobs={jobs} narrow={narrow} done={completed} />
        ) : null}
      </VStack>
    </VStack>
  );
}

function Activity({ jobs, narrow, done }: { jobs: Job[]; narrow: boolean; done: number }) {
  const t = useLocale();
  const [showDone, setShowDone] = useState(false);
  const [selectedID, setDetail] = useState<string>();
  const slot = selectedID ? jobs.findIndex((job) => job.id === selectedID) : -1;
  const current = jobs[slot];
  const detail = current ? { slot, row: current, time: current.time ?? '' } : undefined;
  const [follow, setFollow] = useState(true);
  const inspect = (entry: Entry) => {
    setFollow(false);
    setDetail(entry.row.id);
  };
  return (
    <VStack data-slot="swarm-body" gap={0}>
      <HStack
        data-slot="swarm-section"
        paddingBlock={2}
        justify="between"
        align="center"
        wrap="wrap"
      >
        <Text type="label" weight="semibold">
          {t('swarmAssignments')} · {jobs.length}
          {detail &&
            ` · #${taskNumber(detail)} · ${detail.row.mode === 'team' ? 'Team' : 'Single'}`}
        </Text>
        {detail ? (
          <Button
            variant="ghost"
            size="sm"
            icon={<Icon icon={ChevronUp} />}
            label={t('swarmCollapse')}
            onClick={() => setDetail(undefined)}
          />
        ) : (
          done > 0 && (
            <Button
              variant="ghost"
              size="sm"
              aria-expanded={showDone}
              icon={<Icon icon={showDone ? ChevronDown : ChevronRight} />}
              label={`${t('swarmCompleted')} · ${done}`}
              onClick={() => setShowDone(!showDone)}
            />
          )
        )}
      </HStack>
      {detail ? (
        <ScrollableArea
          key={detail.row.id}
          label={t('swarmAssignments')}
          overscroll="contain"
          height="min(27dvh, 17rem)"
        >
          <VStack data-slot="swarm-detail" paddingInline={2} gap={1}>
            {detail.row.phase && (
              <Text type="supporting" color="secondary">
                {stateLabel(detail.row, t)}
              </Text>
            )}
            <MarkdownText text={detail.row.title ?? ''} />
            {(detail.row.author || detail.row.progress) && (
              <MarkdownText text={activityText(detail.row)} />
            )}
          </VStack>
        </ScrollableArea>
      ) : (
        (showDone || done !== jobs.length) && (
          <VStack data-slot="swarm-roster">
            <ScrollableArea label={t('swarmAssignments')} overscroll="contain" height="100%">
              <List density="compact" edge="flush">
                {jobs.map((row, slot) =>
                  row.status === 'completed' && !showDone ? null : (
                    <ListItem
                      key={row.id}
                      onClick={() => inspect({ row, slot, time: row.time ?? '' })}
                      label={
                        <BoardRow
                          entry={{ row, slot, time: row.time ?? '' }}
                          narrow={narrow}
                          roster
                        />
                      }
                      description={narrow ? <BoardPreview text={preview(row)} /> : undefined}
                      endContent={
                        <HStack align="center" gap={1}>
                          {!!row.sourceTask && (
                            <Text type="supporting" color="secondary" hasTabularNumbers>
                              ←#{row.sourceTask}
                            </Text>
                          )}
                          <Icon icon={ChevronRight} size="sm" color="secondary" />
                        </HStack>
                      }
                    />
                  )
                )}
              </List>
            </ScrollableArea>
          </VStack>
        )
      )}
      <SwarmLog
        jobs={jobs}
        follow={follow}
        selected={detail}
        narrow={narrow}
        onSelect={inspect}
        onFollow={(v) => {
          if (v) setDetail(undefined);
          setFollow(v);
        }}
      />
    </VStack>
  );
}
