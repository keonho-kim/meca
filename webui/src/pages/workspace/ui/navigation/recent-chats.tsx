// Purpose: Reopen a recent request directly from a project's landing screen.
// Pattern: Small projection of existing sidebar data without fetching transcripts.
// Usage: The landing view supplies workspace navigation, also used by the side rail.
// Related: webui/src/pages/workspace/api/session-list.ts, webui/src/pages/workspace/ui/chat/empty-chat.tsx.
import { Button } from '@astryxdesign/core/Button';
import { useMediaQuery } from '@astryxdesign/core/hooks';
import { Icon } from '@astryxdesign/core/Icon';
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { useInfiniteQuery } from '@tanstack/react-query';
import { ArrowUpRight, History, Image as Photo } from 'lucide-react';
import { useMemo } from 'react';
import { sessionPages } from '@/pages/workspace/api/session-list';
import type { Target } from '@/pages/workspace/model/store';
import { useLocale } from '@/shared/i18n';

export function RecentChats({
  workspace,
  navigate,
}: {
  workspace: string;
  navigate: (next: Target) => void;
}) {
  const t = useLocale();
  const locale = useAstryxLocale();
  const small = useMediaQuery('(max-width: 540px), (max-height: 690px)');
  const { data } = useInfiniteQuery(sessionPages(workspace));
  const format = useMemo(
    () =>
      new Intl.DateTimeFormat(locale, {
        month: 'numeric',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
        hourCycle: 'h23',
      }),
    [locale]
  );
  const rows = data?.pages[0]?.items
    ?.filter((s) => s.id && !s.unavailable && (s.lastRequest || s.summary || s.requestImage))
    .slice(0, small ? 2 : 4);
  if (!rows?.length || data?.pageParams[0]) return null;
  return (
    <VStack gap={1} data-slot="recent-chats" role="region" aria-label={t('recentChats')}>
      <HStack gap={2} align="center" data-slot="section-line">
        <Icon icon={History} size="sm" />
        <Text as="h3" type="label" weight="semibold">
          {t('recentChats')}
        </Text>
        <Text type="supporting" color="secondary">
          {t('lastRequest')}
        </Text>
      </HStack>
      {rows.map((row) => {
        const label =
          row.lastRequest ||
          (row.requestImage ? t('attachedImages') : row.summary) ||
          t('untitled');
        const at = Date.parse(row.updated ?? '');
        const time = Number.isFinite(at) ? format.format(at) : '—';
        return (
          <Button
            key={row.id}
            label={`${time} · ${label}`}
            width="100%"
            variant="ghost"
            data-action="recent-chat"
            onClick={() => navigate({ workspace, session: row.id ?? '' })}
          >
            <HStack width="100%" gap={small ? 2 : 4} align="center">
              <Text data-slot="session-time" type="supporting" hasTabularNumbers>
                {time}
              </Text>
              {row.requestImage && <Icon icon={Photo} size="xsm" />}
              <Text maxLines={1} type="body">
                {label}
              </Text>
              <HStack data-slot="actions">
                <Icon icon={ArrowUpRight} size="xsm" color="secondary" />
              </HStack>
            </HStack>
          </Button>
        );
      })}
    </VStack>
  );
}
