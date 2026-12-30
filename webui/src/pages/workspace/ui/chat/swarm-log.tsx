// Purpose: Keep one activity per assignment within a dedicated scroll viewport.
// Pattern: Follow the latest active row until the reader scrolls away or inspects an assignment.
// Usage: SwarmBoard owns the selected detail. The log scrolls only itself.
// Related: webui/src/pages/workspace/model/stream/swarm.ts, webui/src/pages/workspace/ui/chat/swarm-board.tsx.
import { Icon } from '@astryxdesign/core/Icon';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { List, ListItem } from '@astryxdesign/core/List';
import { Markdown } from '@astryxdesign/core/Markdown';
import { ScrollableArea } from '@astryxdesign/core/ScrollableArea';
import { StatusDot } from '@astryxdesign/core/StatusDot';
import { Text } from '@astryxdesign/core/Text';
import { ToggleButton } from '@astryxdesign/core/ToggleButton';
import { Radio } from 'lucide-react';
import { memo, type ReactNode, useCallback, useLayoutEffect, useRef } from 'react';
import {
  type Entry,
  type Job,
  phases,
  states,
  taskNumber,
} from '@/pages/workspace/model/stream/swarm';
import { type CopyKey, useLocale } from '@/shared/i18n';

export function stateLabel(row: Job, t: (key: CopyKey) => string) {
  const { phase, status } = row;
  if (phase === 'receiving' && row.tool) return `${row.tool} · ${t('swarmModel')}`;
  if (phase && Object.hasOwn(phases, phase)) return t(phases[phase as keyof typeof phases]);
  if (row.tool) return row.tool === 'codemode' ? t('commandScript') : row.tool;
  return status && Object.hasOwn(states, status)
    ? t(states[status as keyof typeof states][0])
    : '—';
}

export function activityText(job: Job) {
  const to = job.notify
    ?.split(',')
    .map((name) => (/^\d+$/.test(name) ? `#${name}` : `@${name}`))
    .join(', ');
  const author = to ? `${job.author ?? ''} → ${to}` : job.author;
  return [author, job.progress].filter(Boolean).join(' · ');
}

// Keep list labels small. The expanded reader gets the complete original.
export function preview(job: Job, activity = false) {
  const text = (activity ? activityText(job) : job.title) ?? '';
  return text.trimStart().slice(0, 192).split(/\r?\n/, 1)[0] ?? '';
}

// The entire list row opens the assignment. Avoid nested links and remote images.
const inlineComponents = {
  link: ({ children }: { children: ReactNode }) => children,
  image: ({ alt }: { alt: string }) => alt,
};

export const BoardPreview = memo(function BoardPreview({ text }: { text: string }) {
  return (
    <Markdown display="inline" components={inlineComponents}>
      {text}
    </Markdown>
  );
});

export const BoardRow = memo(
  function BoardRow({
    entry,
    roster = false,
    narrow,
  }: {
    entry: Entry;
    roster?: boolean;
    narrow: boolean;
  }) {
    const t = useLocale();
    const { row, time } = entry;
    const [name, variant] = states[row.status as keyof typeof states];
    return (
      <HStack gap={narrow ? 1 : 3} align="center" width="100%">
        {!narrow && (
          <VStack data-slot="swarm-column" width="4.5rem">
            <Text type="supporting" color="secondary" hasTabularNumbers>
              {time}
            </Text>
          </VStack>
        )}
        <VStack data-slot="swarm-column" width={narrow ? '2.2rem' : '3rem'}>
          <Text type="supporting" weight="semibold" hasTabularNumbers>
            #{taskNumber(entry)}
          </Text>
        </VStack>
        {roster ? (
          <VStack data-slot="swarm-column" width="3.5rem">
            <Text type="supporting" weight="medium">
              {row.mode === 'team' ? 'Team' : 'Single'}
            </Text>
          </VStack>
        ) : (
          <HStack
            data-swarm-status={row.status}
            gap={1.5}
            align="center"
            width={narrow ? '100%' : 'min(7.5rem, 32%)'}
          >
            {!narrow && <StatusDot variant={variant} label={t(name)} />}
            <Text type="supporting" color="primary" weight="medium" maxLines={1} textWrap="nowrap">
              {t(name)}
            </Text>
          </HStack>
        )}
        {!narrow && (
          <VStack data-slot="swarm-value">
            <Text type={roster ? 'body' : 'supporting'} color="primary" maxLines={1}>
              <BoardPreview text={preview(row, !roster)} />
            </Text>
          </VStack>
        )}
      </HStack>
    );
  },
  (prev, next) =>
    prev.entry.time === next.entry.time &&
    prev.entry.row.id === next.entry.row.id &&
    prev.entry.row.status === next.entry.row.status &&
    prev.entry.row.title === next.entry.row.title &&
    prev.entry.row.mode === next.entry.row.mode &&
    prev.entry.row.author === next.entry.row.author &&
    prev.entry.row.notify === next.entry.row.notify &&
    prev.entry.row.progress === next.entry.row.progress &&
    prev.entry.slot === next.entry.slot &&
    prev.narrow === next.narrow &&
    prev.roster === next.roster
);

export function SwarmLog({
  jobs,
  follow,
  narrow,
  selected,
  onSelect,
  onFollow,
}: {
  jobs: Job[];
  follow: boolean;
  narrow: boolean;
  selected?: Entry;
  onSelect: (e: Entry) => void;
  onFollow: (v: boolean) => void;
}) {
  const t = useLocale();
  const viewport = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLUListElement | HTMLOListElement>(null);
  const previous = useRef<Job[]>([]);
  const latest = useRef(0);
  const autoTop = useRef(0);
  const reveal = useCallback(() => {
    const el = viewport.current;
    const item = list.current?.children[latest.current];
    if (!el || !item || el.scrollHeight <= el.clientHeight) return;
    const frame = el.getBoundingClientRect();
    const row = item.getBoundingClientRect();
    const delta =
      row.top < frame.top ? row.top - frame.top : Math.max(0, row.bottom - frame.bottom);
    if (Math.abs(delta) > 1) {
      el.scrollTop += delta;
      autoTop.current = el.scrollTop;
    }
  }, []);
  useLayoutEffect(() => {
    jobs.forEach((job, i) => {
      const prior = previous.current[i];
      if (
        !prior ||
        prior.id !== job.id ||
        prior.status !== job.status ||
        prior.author !== job.author ||
        prior.progress !== job.progress ||
        prior.notify !== job.notify
      )
        latest.current = i;
    });
    previous.current = jobs;
  }, [jobs]);
  // One pending scroll per burst. Reading or closing the board cancels it.
  const timer = useRef<number | undefined>(undefined);
  useLayoutEffect(() => {
    if (!follow) return;
    return () => {
      window.clearTimeout(timer.current);
      timer.current = undefined;
    };
  }, [follow]);
  useLayoutEffect(() => {
    if (!follow || jobs.length === 0 || timer.current !== undefined) return;
    timer.current = window.setTimeout(() => {
      timer.current = undefined;
      reveal();
    }, 250);
  }, [follow, jobs, reveal]);
  return (
    <>
      <HStack data-slot="swarm-section" paddingBlock={2} align="center" justify="between" gap={1}>
        <Text type="label" weight="semibold">
          {t('swarmActivity')} · {jobs.length}
        </Text>
        <ToggleButton
          icon={<Icon icon={Radio} />}
          size="sm"
          label={t('swarmFollow')}
          isPressed={follow}
          onPressedChange={onFollow}
        />
      </HStack>
      <VStack data-slot="swarm-log">
        <ScrollableArea
          ref={viewport}
          height="100%"
          label={t('swarmActivity')}
          overscroll="contain"
          onScroll={(event) => {
            if (
              follow &&
              !selected &&
              Math.abs(event.currentTarget.scrollTop - autoTop.current) > 1
            )
              onFollow(false);
          }}
        >
          <List ref={list} density="compact" edge="flush">
            {jobs.map((row, slot) => {
              const entry = { row, slot, time: row.updated ?? row.time ?? '—' };
              return (
                <ListItem
                  key={row.id}
                  isSelected={selected?.row.id === row.id}
                  label={<BoardRow entry={entry} narrow={narrow} />}
                  description={
                    narrow ? <BoardPreview text={preview(entry.row, true)} /> : undefined
                  }
                  onClick={() => onSelect(entry)}
                />
              );
            })}
          </List>
        </ScrollableArea>
      </VStack>
    </>
  );
}
