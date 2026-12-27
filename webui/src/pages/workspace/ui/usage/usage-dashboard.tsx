// Purpose: Show saved usage without polling or loading conversation transcripts.
// Pattern: On-demand, scope-keyed dashboard with compact totals and drill-downs.
// Usage: Mounted by the workspace usage tab only while it is visible.
// Related: internal/storage/sqlite/report.go, webui/src/pages/workspace/ui/usage/usage-trends.tsx.
import { Collapsible } from '@astryxdesign/core/Collapsible';
import { Grid } from '@astryxdesign/core/Grid';
import { Heading } from '@astryxdesign/core/Heading';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl';
import { Text } from '@astryxdesign/core/Text';
import { useQuery } from '@tanstack/react-query';
import { RefreshCw } from 'lucide-react';
import { useState } from 'react';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { activeTask } from '@/pages/workspace/model/task-state';
import { measurementFormatters } from '@/pages/workspace/ui/chat/format-statistics';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { providerColor, UsageTrends } from '@/pages/workspace/ui/usage/usage-trends';
import { call, type StatisticsJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

type Usage = NonNullable<StatisticsJson['usage']>;

export default function UsageDashboard({ target }: { target: Target }) {
  const t = useLocale();
  const [scope, setScope] = useState('all');
  const session = scope === 'current' && target.workspace ? target.session : '';
  const { data, isError, isFetching, refetch } = useQuery({
    queryKey: ['usage-report', session ? target.workspace : '', session],
    queryFn: async ({ signal }) =>
      session
        ? (
            await call(
              target.workspace,
              { sessionUsage: { sessionId: session, trends: true } },
              signal
            )
          ).usage
        : (await call('', { allUsage: {} }, signal)).usage,
    refetchOnWindowFocus: false,
    gcTime: 0,
    retry: false,
  });
  const scopeLabel =
    !session && data ? `${t('allSessions')} · ${data.sessions ?? 0}` : t('allSessions');
  return (
    <VStack gap={5} data-slot="usage-page" data-testid="usage-report" aria-busy={isFetching}>
      <HStack align="center" justify="between" gap={2} wrap="wrap">
        <Heading level={2} data-slot="usage-heading" type="display-3">
          {t('usage')}
        </Heading>
        {target.session && target.workspace ? (
          <SegmentedControl label={t('usage')} size="sm" value={scope} onChange={setScope}>
            <SegmentedControlItem value="all" label={scopeLabel} />
            <SegmentedControlItem value="current" label={t('currentChat')} />
          </SegmentedControl>
        ) : (
          <Text type="label" weight="semibold">
            {scopeLabel}
          </Text>
        )}
        <HStack align="center" gap={2} data-slot="actions">
          <IconButton
            variant="ghost"
            icon={<Icon icon={RefreshCw} />}
            label={t('refresh')}
            isLoading={isFetching}
            onClick={() => void refetch()}
          />
        </HStack>
      </HStack>
      {isError ? (
        <Text role="alert">{t('usageUnavailable')}</Text>
      ) : data ? (
        <Report usage={data} current={session ? target : undefined} />
      ) : (
        <Text role="status">{t('loading')}</Text>
      )}
    </VStack>
  );
}

function Report({ usage: u, current }: { usage: Usage; current?: Target }) {
  const t = useLocale();
  const locale = useAstryxLocale();
  const { costAmount, dayAmount, usageDetails, throughput } = measurementFormatters(locale);
  const percent = new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 1 });
  const counts = new Intl.NumberFormat(locale);
  const cost =
    typeof u.cost === 'number'
      ? costAmount(
          u.cost,
          u.costs?.some((row) => row.estimated)
        ) + (u.costPartial ? '+' : '')
      : '—';
  const hit =
    u.input && u.input !== '0' && u.measuredInput === u.input
      ? percent.format(Number(u.cacheRead ?? 0) / Number(u.input))
      : '—';
  const today = u.trends?.days?.at(-1);
  const metrics = [
    ['usageTotalCost', cost],
    ['usageToday', today ? dayAmount(today, !!u.unavailableSessions) : '—'],
    ['inputTokens', counts.format(BigInt(u.input ?? 0))],
    ['outputTokens', counts.format(BigInt(u.output ?? 0))],
    ['cacheHitRate', hit],
  ] as const;
  const details = usageDetails(u, t);
  if (current && typeof u.sessionTps === 'number')
    details.push(`${t('sessionTPS')} ${throughput({ tps: u.sessionTps })}`);
  return (
    <>
      <Grid columns={{ minWidth: 320, max: 2 }} gap={4}>
        {[metrics.slice(0, 2), metrics.slice(2)].map((pair) => (
          <Grid key={pair[0]?.[0]} columns={pair.length} gap={2}>
            {pair.map(([label, value]) => (
              <VStack key={label} gap={1}>
                <Text color="secondary" type="supporting">
                  {t(label)}
                </Text>
                <Text
                  data-slot="usage-value"
                  color={label === 'usageTotalCost' && u.cost !== undefined ? 'accent' : 'primary'}
                  size="lg"
                  weight="bold"
                  hasTabularNumbers
                >
                  {value}
                </Text>
              </VStack>
            ))}
          </Grid>
        ))}
      </Grid>
      {!!u.costPartial && u.cost !== undefined && (
        <Text type="supporting" color="secondary">
          {t('usagePartial')}
        </Text>
      )}
      {!!u.unavailableSessions && (
        <Text type="supporting">
          {t('usageUnavailable')} · {u.unavailableSessions}
        </Text>
      )}
      {u.trends && (
        <UsageTrends
          trends={u.trends}
          alreadyPartial={u.costPartial}
          unavailable={!!u.unavailableSessions}
        />
      )}
      {!!u.costs?.length && (
        <VStack gap={3}>
          <PanelHeading title={t('usageByModel')} />
          {u.costs.map((row) => {
            const amount = Number(row.usd ?? 0);
            const ratio = typeof u.cost === 'number' && u.cost > 0 ? amount / u.cost : undefined;
            const i = u.trends?.providers?.findIndex((p) => p.provider === row.provider) ?? -1;
            const color = providerColor(i);
            return (
              <VStack key={JSON.stringify([row.provider, row.model])} gap={1}>
                <HStack align="center" justify="between" gap={2} wrap="wrap">
                  <VStack data-slot="usage-name">
                    <Text type="supporting" data-content="value">
                      {row.provider} · {row.model}
                    </Text>
                  </VStack>
                  <HStack gap={3}>
                    {ratio !== undefined && (
                      <Text type="supporting" color="secondary" hasTabularNumbers>
                        {percent.format(ratio)}
                      </Text>
                    )}
                    <Text type="supporting" weight="semibold" hasTabularNumbers>
                      {costAmount(amount, row.estimated)}
                    </Text>
                  </HStack>
                </HStack>
                {ratio !== undefined && (
                  <HStack data-slot="usage-share" aria-hidden="true">
                    <HStack
                      width={`${Math.min(100, ratio * 100)}%`}
                      data-slot="usage-fill"
                      data-series={color}
                    />
                  </HStack>
                )}
              </VStack>
            );
          })}
        </VStack>
      )}
      {(!!details.length || current) && (
        <Collapsible trigger={t('executionInfo')} defaultIsOpen={false}>
          <VStack gap={1}>
            {details.map((part) => (
              <Text key={part} type="supporting" hasTabularNumbers>
                {part}
              </Text>
            ))}
            {current && <RequestDetails target={current} empty={!details.length} />}
          </VStack>
        </Collapsible>
      )}
    </>
  );
}

function RequestDetails({ target, empty }: { target: Target; empty: boolean }) {
  const t = useLocale();
  const stats = useWorkspaceStore((s) => s.statistics);
  const running = useWorkspaceStore((s) => !!activeTask(target, s.tasks));
  const { throughput } = measurementFormatters(useAstryxLocale());
  const parts = [
    running && `${t('activeCalls')} ${stats?.activeCalls ?? 0}`,
    running && !!stats?.pendingUsage && `${t('pendingUsage')} ${stats.pendingUsage}`,
    stats?.modelWaitMillis != null && `${t('modelQueue')} ${stats.modelWaitMillis} ms`,
    stats?.preparationMillis != null && `${t('requestPrep')} ${stats.preparationMillis} ms`,
    stats?.firstOutputMillis != null && `TTFT ${stats.firstOutputMillis} ms`,
    typeof stats?.throughputTps === 'number' &&
      `${t('totalThroughput')} ${throughput({ tps: stats.throughputTps })}`,
  ].filter(Boolean);
  if (!parts.length && empty) return <Text type="supporting">{t('usageNoData')}</Text>;
  return parts.map((part) => (
    <Text key={String(part)} type="supporting" hasTabularNumbers>
      {part}
    </Text>
  ));
}
