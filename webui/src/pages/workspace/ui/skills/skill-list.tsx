// Purpose: Browse bounded skill metadata and insert one skill from its list row.
// Pattern: Virtualized Astryx selection list.
// Usage: The shared skill browser uses this list in work areas and composer dialogs.
// Related: webui/src/pages/workspace/ui/skills/skills.tsx, webui/src/pages/workspace/ui/focused-range.ts.

import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { VStack } from '@astryxdesign/core/Layout';
import { List, ListItem } from '@astryxdesign/core/List';
import { Spinner } from '@astryxdesign/core/Spinner';
import { Text } from '@astryxdesign/core/Text';
import { TextInput } from '@astryxdesign/core/TextInput';
import { Tooltip } from '@astryxdesign/core/Tooltip';
import { useInfiniteQuery } from '@tanstack/react-query';
import { useVirtualizer } from '@tanstack/react-virtual';
import { BookOpen, Plus } from 'lucide-react';
import { useCallback, useMemo, useRef } from 'react';
import type { Target } from '@/pages/workspace/model/store';
import { useFocusedRange } from '@/pages/workspace/ui/focused-range';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { call, queries } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
import { VirtualWindow } from '@/shared/ui/virtual-window';
export function useSkillCatalog(workspace: string, query: string) {
  const list = useInfiniteQuery({
    queryKey: ['skills', workspace],
    initialPageParam: '',
    maxPages: 4,
    queryFn: async ({ pageParam, signal }) =>
      (await call(workspace, { listSkills: { cursor: pageParam, limit: 32 } }, signal)).skills,
    getNextPageParam: (value) => value.nextCursor || undefined,
  });
  const items = useMemo(() => list.data?.pages.flatMap((v) => v.items ?? []) ?? [], [list.data]);
  const visible = useMemo(() => {
    const needle = query.trim().replace(/^\$/, '').toLowerCase();
    if (!needle) return items;
    return items.filter((v) => `${v.name} ${v.id} ${v.description}`.toLowerCase().includes(needle));
  }, [items, query]);
  return { list, visible };
}

export function SkillList({
  target,
  id,
  catalog,
  onSelect,
  onInsert,
  query,
  search,
}: {
  target: Target;
  id: string;
  catalog: ReturnType<typeof useSkillCatalog>;
  onSelect: (id: string) => void;
  onInsert: (mention: string) => void;
  query: string;
  search: (query: string) => void;
}) {
  const t = useLocale();
  const { list, visible } = catalog;
  const scroller = useRef<HTMLDivElement>(null);
  const keys = useMemo(() => visible.map((value, index) => value.id ?? index), [visible]);
  const { rangeExtractor, setFocused } = useFocusedRange(keys);
  const getItemKey = useCallback((index: number) => keys[index] ?? index, [keys]);
  const virtual = useVirtualizer({
    count: visible.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => 72,
    overscan: 2,
    getItemKey,
    rangeExtractor,
  });
  return (
    <VStack gap={3} padding={3} height="100%" minHeight={0}>
      <PanelHeading title={t('browseSkills')} />
      <TextInput label={t('searchSkills')} value={query} onChange={search} hasAutoFocus />
      {!!list.data?.pageParams[0] && (
        <Button
          label={t('listStart')}
          onClick={() =>
            queries.resetQueries({ queryKey: ['skills', target.workspace], exact: true })
          }
        />
      )}
      {list.isPending && <Spinner label={t('loading')} />}
      {list.error && (
        <Button
          label={t('retry')}
          onClick={() =>
            queries.resetQueries({ queryKey: ['skills', target.workspace], exact: true })
          }
        />
      )}
      <VStack ref={scroller} height={visible.length ? '100%' : 0} minHeight={0} isScrollable>
        <List
          data-virtual-list
          onBlurCapture={(event) => {
            if (!event.currentTarget.contains(event.relatedTarget)) setFocused(null);
          }}
        >
          <VirtualWindow
            window={virtual.getVirtualItems()}
            total={virtual.getTotalSize()}
            spacerAs="li"
          >
            {(row) => {
              const skill = visible[row.index];
              if (!skill) return null;
              return (
                <ListItem
                  key={skill.id}
                  ref={virtual.measureElement}
                  data-index={row.index}
                  onFocusCapture={() => setFocused(keys[row.index] ?? null)}
                  label={
                    <Text maxLines={1} hasTruncateTooltip>
                      {skill.name}
                    </Text>
                  }
                  description={skill.description}
                  data-testid="skill-entry"
                  startContent={<Icon icon={BookOpen} />}
                  isSelected={id === skill.id}
                  endContent={
                    <Tooltip content={t('insertSkill')}>
                      <IconButton
                        label={`${skill.name} ${t('insertSkill')}`}
                        variant="ghost"
                        icon={<Icon icon={Plus} />}
                        isDisabled={!target.workspace}
                        onClick={(event) => {
                          event.stopPropagation();
                          onInsert(skill.id || skill.name || '');
                        }}
                      />
                    </Tooltip>
                  }
                  onClick={() => {
                    onSelect(skill.id ?? '');
                  }}
                />
              );
            }}
          </VirtualWindow>
        </List>
      </VStack>
      {list.isSuccess && !visible.length && <Text color="secondary">{t('noSkills')}</Text>}
      {list.data?.pages
        .flatMap((v) => v.diagnostics ?? [])
        .map((value) => (
          <Banner key={value.id} status="warning" title={value.message} />
        ))}
      {list.hasNextPage && (
        <Button
          label={t('loadMore')}
          onClick={() => list.fetchNextPage()}
          isDisabled={list.isFetchingNextPage}
        />
      )}
    </VStack>
  );
}
