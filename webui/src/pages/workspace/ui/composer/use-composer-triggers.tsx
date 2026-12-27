// Purpose: Bind native metadata searches and localized command descriptions to Astryx triggers.
// Pattern: UI-owned Astryx trigger adapter with cancellable metadata searches.
// Usage: Composer supplies these trigger definitions to ChatComposerInput.
// Related: webui/src/shared/api/client.ts, webui/src/pages/workspace/ui/composer/composer.tsx.

import type { ChatComposerTrigger } from '@astryxdesign/core/Chat';
import { Icon } from '@astryxdesign/core/Icon';
import { VStack } from '@astryxdesign/core/Layout';
import {
  createStaticSource,
  type SearchableItem,
  type SearchSource,
  TypeaheadItem,
} from '@astryxdesign/core/Typeahead';
import { useQuery } from '@tanstack/react-query';
import {
  BookOpen,
  ChartColumn,
  Command,
  File,
  FolderOpen,
  Languages,
  type LucideIcon,
  Minimize2,
  Network,
  Settings,
} from 'lucide-react';
import { useEffect, useMemo } from 'react';
import { reportError } from '@/entities/server-session';
import { call } from '@/shared/api';
import { type CopyKey, useLocale } from '@/shared/i18n';
import { utf8Bytes } from '@/shared/lib/utf8';
import { referenceToken } from '@/shared/ui/reference-token';

const commandDisplay: Partial<Record<string, { description: CopyKey; icon: LucideIcon }>> = {
  '!mcp': { description: 'mcp', icon: Settings },
  '!model': { description: 'commandModel', icon: Settings },
  '!language': { description: 'commandLanguage', icon: Languages },
  '!dir': { description: 'commandFiles', icon: FolderOpen },
  '!mode': { description: 'commandMode', icon: Network },
  '!usage': { description: 'allSessions', icon: ChartColumn },
  '!config': { description: 'executionInfo', icon: Settings },
  '!skills': { description: 'commandSkills', icon: BookOpen },
  '!compact': { description: 'commandCompact', icon: Minimize2 },
};

export function useComposerTriggers(workspace: string) {
  const t = useLocale();
  const catalog = useQuery({
    queryKey: ['command-catalog'],
    queryFn: async ({ signal }) =>
      (await call('', { commandCatalog: {} }, signal)).commandCatalog.items ?? [],
  });
  const commands = useMemo<SearchSource>(
    () =>
      createStaticSource(
        (catalog.data ?? []).map((item) => {
          const name = item.name ?? '';
          const key = commandDisplay[name]?.description;
          return {
            id: name,
            label: name,
            auxiliaryData: key ? String(t(key)) : (item.description ?? ''),
          };
        }),
        { keywords: (item) => [item.auxiliaryData] }
      ),
    [catalog.data, t]
  );
  const skills = useSkillSuggestions(workspace);
  const files = useSuggestions(workspace, false, true);
  const triggers = useMemo<ChatComposerTrigger[]>(
    () => [
      {
        character: '!',
        menuLabel: t('toolCommand'),
        emptySearchText: t('noCandidate'),
        loadingText: t('loading'),
        searchSource: commands,
        renderItem: renderSuggestion,
        onSelect: (item) => item.id,
      },
      {
        character: '@',
        menuLabel: t('files'),
        emptySearchText: t('noCandidate'),
        loadingText: t('loading'),
        searchSource: files,
        renderItem: renderSuggestion,
        onSelect: (item) => item.id,
      },
      {
        character: '$',
        menuLabel: t('skills'),
        emptySearchText: t('noCandidate'),
        loadingText: t('loading'),
        searchSource: skills,
        renderItem: renderSuggestion,
        onSelect: (item) => referenceToken(item.id, item.label),
      },
    ],
    [commands, skills, files, t]
  );
  return { triggers, commands };
}

// The editor and dialog each cancel only their own outstanding search.
export function useSkillSuggestions(workspace: string, palette = false) {
  return useSuggestions(workspace, palette, false);
}
function useSuggestions(workspace: string, palette: boolean, paths: boolean) {
  const skills = useMemo<SearchSource>(() => {
    // A palette lives for one opening. Inline suggestions must not outlive the trigger menu.
    const results = new Map<string, SearchableItem[]>();
    // Vary the file delay with the last successful lookup, including transport.
    let pathDelay = 16;
    let pending:
      | { prefix: string; controller: AbortController; result: Promise<SearchableItem[]> }
      | undefined;
    const cancel = () => {
      pending?.controller.abort();
      pending = undefined;
    };
    const lookup = async (prefix: string, signal: AbortSignal) => {
      try {
        // ChatComposerInput probes search('') before invoking the actual query.
        // Waiting here lets both that probe and rapid keystrokes be cancelled before I/O.
        if (!palette || prefix) {
          await new Promise<void>((resolve) => {
            const timer = setTimeout(resolve, paths ? pathDelay : 120);
            signal.addEventListener(
              'abort',
              () => {
                clearTimeout(timer);
                resolve();
              },
              { once: true }
            );
          });
          if (signal.aborted) return [];
        }
        if (paths) {
          const started = performance.now();
          const { directory } = await call(workspace, { directory: { query: prefix } }, signal);
          if (signal.aborted) return [];
          pathDelay = Math.min(90, Math.max(16, performance.now() - started));
          return (directory.items ?? []).flatMap((file) =>
            file.reference && file.name
              ? [{ id: file.reference, label: file.name + (file.directory ? '/' : '') }]
              : []
          );
        }
        const reply = await call(workspace, { suggestSkills: { prefix } }, signal);
        if (signal.aborted) return [];
        const items = (reply.skills.items ?? []).slice(0, palette ? 32 : 8).map((skill) => ({
          id: `$${skill.id || skill.name || ''}`,
          label: `$${skill.name ?? ''}`,
          auxiliaryData: skill.description,
        }));
        if (palette) {
          if (results.size >= 8) results.delete(results.keys().next().value ?? '');
          results.set(prefix, items);
        }
        return items;
      } catch (error) {
        if (!signal.aborted) reportError(error);
        return [];
      }
    };
    const search = (prefix: string) => {
      if (
        paths
          ? prefix.length > 1024 || utf8Bytes(prefix) > 1024
          : prefix.length > 512 || !/^[a-z0-9:.-]*$/.test(prefix)
      ) {
        cancel();
        return [];
      }
      if (pending?.prefix === prefix) return pending.result;
      cancel();
      const cached = results.get(prefix);
      if (cached) return cached;
      const controller = new AbortController();
      const result = lookup(prefix, controller.signal).finally(() => {
        if (pending?.controller === controller) pending = undefined;
      });
      pending = { prefix, controller, result };
      return result;
    };
    return { search, bootstrap: () => search(''), cancel };
  }, [workspace, palette, paths]);
  useEffect(() => () => skills.cancel?.(), [skills]);
  return skills;
}

export function renderSuggestion(item: SearchableItem) {
  return <Suggestion item={item} />;
}

// Open trigger menus retain the original items across locale changes.
function Suggestion({ item }: { item: SearchableItem }) {
  const t = useLocale();
  const display = commandDisplay[item.id];
  const icon =
    display?.icon ??
    (item.id.startsWith('$')
      ? BookOpen
      : item.id.startsWith('[')
        ? item.label.endsWith('/')
          ? FolderOpen
          : File
        : Command);
  const description = typeof item.auxiliaryData === 'string' ? item.auxiliaryData : undefined;
  return (
    <VStack width="100%" gap={0}>
      <TypeaheadItem
        item={item}
        icon={<Icon icon={icon} size="sm" />}
        description={display ? t(display.description) : description}
      />
    </VStack>
  );
}
