// Purpose: Show installation-wide totals and per-model costs only while execution settings are open.
// Pattern: On-demand query with no idle polling.
// Usage: ExecutionSettings mounts this for the active panel.
// Related: internal/storage/sqlite/report.go, webui/src/pages/workspace/ui/chat/format-statistics.ts.
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { useQuery } from '@tanstack/react-query';
import { measurementFormatters } from '@/pages/workspace/ui/chat/format-statistics';
import { call } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

export function AllUsage() {
  const t = useLocale();
  const { tokenSummary, usageDetails, costAmount } = measurementFormatters(useAstryxLocale());
  const { data, isError } = useQuery({
    queryKey: ['allUsage'],
    queryFn: async ({ signal }) => (await call('', { allUsage: {} }, signal)).usage,
    refetchOnWindowFocus: false,
    retry: false,
  });
  return (
    <VStack gap={3}>
      <Text type="label" weight="semibold">
        {t('allSessions')}
        {data && ` · ${data.sessions ?? 0}`}
      </Text>
      <Text type="supporting" color="secondary" hasTabularNumbers>
        {isError
          ? t('usageUnavailable')
          : data
            ? [...tokenSummary(data, t), ...usageDetails(data, t)].join(' · ')
            : t('loading')}
      </Text>
      {!!data?.unavailableSessions && (
        <Text type="supporting">
          {t('usageUnavailable')} · {data.unavailableSessions}
        </Text>
      )}
      {data?.costs?.map((row) => (
        <HStack
          key={JSON.stringify([row.provider, row.model])}
          gap={2}
          justify="between"
          wrap="wrap"
        >
          <Text type="supporting">
            {row.provider} · {row.model}
          </Text>
          <Text type="supporting" weight="medium" hasTabularNumbers>
            {costAmount(Number(row.usd ?? 0), row.estimated)}
          </Text>
        </HStack>
      ))}
    </VStack>
  );
}
