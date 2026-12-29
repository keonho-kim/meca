// Purpose: Browse bounded skill metadata and insert one skill from its list row.
// Pattern: Virtualized Astryx selection list.
// Usage: The shared skill browser uses this list in work areas and composer dialogs.
// Related: webui/src/pages/workspace/ui/skills/skills.tsx, webui/src/pages/workspace/ui/focused-range.ts.

import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { VStack } from '@astryxdesign/core/Layout';
import { ListItem } from '@astryxdesign/core/List';
import { Spinner } from '@astryxdesign/core/Spinner';
import { Text } from '@astryxdesign/core/Text';
import { TextInput } from '@astryxdesign/core/TextInput';
import { Tooltip } from '@astryxdesign/core/Tooltip';
import { useInfiniteQuery } from '@tanstack/react-query';
import { BookOpen, Plus } from 'lucide-react';
import { useMemo } from 'react';
import type { Target } from '@/pages/workspace/model/store';
import { FocusedList } from '@/pages/workspace/ui/focused-list';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { call, queries } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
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
  const reset = () => queries.resetQueries({ queryKey: ['skills', target.workspace], exact: true });
  return (
    <VStack gap={3} padding={3} height="100%" minHeight={0}>
      <PanelHeading title={t('browseSkills')} />
      <TextInput label={t('searchSkills')} value={query} onChange={search} hasAutoFocus />
      {!!list.data?.pageParams[0] && <Button label={t('listStart')} onClick={reset} />}
      {list.isPending && <Spinner label={t('loading')} />}
      {list.error && <Button label={t('retry')} onClick={reset} />}
      <FocusedList items={visible} estimate={72}>
        {(skill, row) => (
          <ListItem
            {...row}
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
        )}
      </FocusedList>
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
