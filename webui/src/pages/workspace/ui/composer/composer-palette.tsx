// Purpose: Keep quick commands and skill insertion alongside keyboard-accessible drill-in navigation.
// Pattern: Dialog-local navigation stack with one active cancellable discovery query.
// Usage: Composer opens this palette for the current workspace and draft.
// Related: webui/src/pages/workspace/model/composer/palette.ts, webui/src/pages/workspace/ui/composer/palette-preview.tsx.
import { Button } from '@astryxdesign/core/Button';
import { CommandPalette, CommandPaletteInput } from '@astryxdesign/core/CommandPalette';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { createStaticSource, type SearchSource } from '@astryxdesign/core/Typeahead';
import { useQuery } from '@tanstack/react-query';
import { useMemo, useRef, useState } from 'react';
import {
  categories,
  type Destination,
  type Page,
  readSection,
  type Section,
} from '@/pages/workspace/model/composer/palette';
import { PalettePreview } from '@/pages/workspace/ui/composer/palette-preview';
import {
  renderSuggestion,
  useSkillSuggestions,
} from '@/pages/workspace/ui/composer/use-composer-triggers';
import { MCPInput } from '@/pages/workspace/ui/settings/mcp-input';
import { useLocale, useTranslationCatalog } from '@/shared/i18n';

type Props = {
  workspace: string;
  commands: SearchSource;
  select: (value: string) => void;
  insert: (text: string, skill?: string) => void;
  close: () => void;
};
type Preview = Extract<Destination, { kind: 'reference' | 'capability' }>;
export default function ComposerPalette({ workspace, commands, select, insert, close }: Props) {
  const t = useLocale();
  const skills = useSkillSuggestions(workspace, true);
  const [stack, setStack] = useState<Page[]>([]);
  const [previews, setPreviews] = useState<Preview[]>([]);
  const preview = previews.at(-1);
  const page = stack.at(-1);
  const locale = useTranslationCatalog((state) => state.locale);
  // Keep just the preceding page while paging a cursor. Going back should not reconnect.
  const [prior, remember] = useState<{ page: Page; data: Section; locale: string }>();
  const back = () => setStack((previous) => previous.slice(0, -1));
  const section = useQuery({
    queryKey: ['palette', workspace, page, locale],
    initialData: prior && prior.page === page && prior.locale === locale ? prior.data : undefined,
    enabled: !!page,
    gcTime: 0,
    retry: false,
    staleTime: Infinity,
    queryFn: ({ signal }) => (page ? readSection(workspace, page, t, signal) : null),
  });
  function push(next: Page) {
    remember(
      page && section.data && section.data.next === next
        ? { page, data: section.data, locale }
        : undefined
    );
    setStack((previous) => [...previous, next]);
  }
  const source = useMemo<SearchSource>(() => {
    if (page)
      return createStaticSource(section.data?.items ?? [], {
        keywords: (item) => [item.auxiliaryData ?? ''],
      });
    const search = async (text: string) => {
      const query = text.trim();
      if (query.startsWith('!')) return commands.search(query.slice(1));
      if (query.startsWith('$')) return skills.search(query.slice(1));
      const [actions, mentions] = await Promise.all([commands.search(query), skills.search(query)]);
      return [...actions, ...mentions];
    };
    return { search, bootstrap: () => search(''), cancel: skills.cancel };
  }, [commands, skills, page, section.data]);
  // Astryx requests a close immediately after choosing an item. Resolve it once
  // as a navigation step, a final selection, or a dismissal.
  const selection = useRef<string | undefined>(undefined);
  function finish() {
    const id = selection.current;
    selection.current = undefined;
    if (!id) {
      if (page) back();
      else close();
      return;
    }
    if (!page) {
      select(id);
      close();
      return;
    }
    const action = section.data?.items.find((item) => item.id === id)?.to;
    if (!action) return;
    switch (action.kind) {
      case 'insert':
        select(`$${action.skill}`);
        close();
        return;
      case 'reference':
      case 'capability':
        setPreviews([action]);
        return;
      default:
        push(action);
    }
  }
  function heading() {
    if (!page) return t('commandPalette');
    switch (page.kind) {
      case 'skills':
        return t('skills');
      case 'skill':
        return `$${page.name} · ${t('skillReferences')}`;
      case 'servers':
        return t('mcp');
      case 'server':
        return page.server.name;
      case 'collection':
        return `${page.server.name} · ${t(categories[page.category])}`;
    }
  }
  const title = heading();
  if (preview)
    return (
      <PalettePreview
        workspace={workspace}
        value={preview}
        key={preview.kind === 'reference' ? preview.path : preview.mention}
        back={() => setPreviews((history) => history.slice(0, -1))}
        follow={(next) => setPreviews((history) => [...history.slice(-15), next])}
        insert={(text, skill) => {
          insert(text, skill);
          close();
        }}
      />
    );
  const empty = section.isFetching
    ? t('loading')
    : section.error
      ? t('readError')
      : t('searchEmpty');
  return (
    <CommandPalette
      key={stack.length}
      isOpen
      label={title}
      input={
        <CommandPaletteInput
          label={title}
          placeholder={page ? title : `! ${t('toolCommand')} · $ ${t('skills')}`}
        />
      }
      searchSource={source}
      emptySearchText={empty}
      emptyBootstrapText={empty}
      renderItem={renderSuggestion}
      onValueChange={(id) => {
        selection.current = id;
      }}
      onOpenChange={(open) => {
        if (!open) finish();
      }}
      footer={
        <VStack gap={2} padding={3}>
          {page?.kind === 'server' && (
            <Text type="supporting" color="secondary">
              {t('mcpListHint')}
            </Text>
          )}
          {page?.kind === 'collection' && section.isFetching && (
            <MCPInput workspace={workspace} busy />
          )}
          <HStack align="center" gap={2} wrap="wrap">
            {page ? (
              <Button label={t('back')} variant="ghost" onClick={back} />
            ) : (
              <>
                <Button
                  label={t('browseSkills')}
                  variant="ghost"
                  onClick={() => push({ kind: 'skills' })}
                />
                <Button
                  label={t('browseMCP')}
                  variant="ghost"
                  onClick={() => push({ kind: 'servers' })}
                />
              </>
            )}
            {page?.kind === 'servers' && (
              <Button
                variant="ghost"
                label={t('mcpConfig')}
                onClick={() => {
                  select('!mcp');
                  close();
                }}
              />
            )}
            {section.error && (
              <Button variant="ghost" label={t('retry')} onClick={() => void section.refetch()} />
            )}
            {section.data?.next && (
              <Button
                variant="ghost"
                label={t('pageNext')}
                onClick={() => {
                  if (section.data?.next) push(section.data.next);
                }}
              />
            )}
            {page && <Button label={t('close')} variant="ghost" onClick={close} />}
          </HStack>
        </VStack>
      }
    />
  );
}
