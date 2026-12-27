// Purpose: Align daily token totals and absolute provider costs on the same 14 UTC dates.
// Pattern: Fixed-size SVG projections with equivalent daily values available as text.
// Usage: The usage panel passes the validated, server-aggregated series.
// Related: internal/serverapi/state_values.go, webui/src/pages/workspace/ui/usage/usage-dashboard.tsx.
import { Collapsible } from '@astryxdesign/core/Collapsible';
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { measurementFormatters } from '@/pages/workspace/ui/chat/format-statistics';
import { Chart } from '@/pages/workspace/ui/usage/usage-chart';
import type { StatisticsJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

type Trends = NonNullable<NonNullable<StatisticsJson['usage']>['trends']>;
const series = ['var(--meca-teal)', 'var(--meca-violet)', 'var(--meca-amber)', 'var(--meca-rose)'];
export function providerColor(index: number) {
  return series[index] ?? 'var(--color-text-secondary)';
}

export function UsageTrends({
  trends,
  alreadyPartial,
}: {
  trends: Trends;
  alreadyPartial?: boolean;
}) {
  const t = useLocale();
  const locale = useAstryxLocale();
  const { costAmount } = measurementFormatters(locale);
  const counts = new Intl.NumberFormat(locale);
  const dates = new Intl.DateTimeFormat(locale, {
    month: 'short',
    day: 'numeric',
    timeZone: 'UTC',
  });
  const providers = (trends.providers ?? []).map((p, i) => {
    const amounts = (p.usd ?? []).map(Number);
    return {
      name: p.other ? t('usageOtherProviders') : p.provider || t('usageUnattributed'),
      amounts,
      color: providerColor(p.provider ? i : -1),
      total: costAmount(
        amounts.reduce((a, b) => a + b, 0),
        p.estimated
      ),
      estimated: p.estimated,
    };
  });
  const compact = new Intl.NumberFormat(locale, {
    notation: 'compact',
    maximumSignificantDigits: 3,
  });
  const estimated = providers.some((p) => p.estimated);
  const days = (trends.days ?? []).map((day, i) => {
    const price = typeof day.cost === 'number' ? day.cost : undefined;
    return {
      id: day.date,
      label: dates.format(Date.parse(day.date ?? '')),
      tokens: Number(day.tokens ?? 0),
      cost: price,
      partial: day.partial,
      amount: price === undefined ? '—' : costAmount(price, estimated) + (day.partial ? '+' : ''),
      charges: providers
        .filter((p) => p.amounts[i])
        .map((p) => `${p.name} ${costAmount(p.amounts[i] ?? 0, p.estimated)}`)
        .join(' · '),
    };
  });
  const peak = Math.max(...days.map((d) => d.tokens));
  const peakCost = Math.max(...days.map((d) => d.cost ?? 0));
  const priced = days.some((d) => d.cost !== undefined);
  const partial = days.some((d) => d.partial);
  const sum = days.reduce((n, d) => n + d.tokens, 0);
  const cost = days.reduce((n, d) => n + (d.cost ?? 0), 0);
  const timeline = (
    <HStack gap={2}>
      <VStack data-slot="usage-axis" aria-hidden />
      <HStack justify="between" gap={1} data-slot="usage-plot">
        {[days.at(0), days.at(6), days.at(-1)].map((d) => (
          <Text type="supporting" key={d?.id} color="secondary" hasTabularNumbers>
            {d?.label}
          </Text>
        ))}
      </HStack>
    </HStack>
  );
  const x = (i: number) => ((i + 0.5) * 100) / days.length;
  const y = (v: number) => 96 - (v / Math.max(1, peak)) * 92;
  if (!priced && !partial && !sum)
    return (
      <Text type="supporting" color="secondary">
        {t('usageDays')} · {t('usageNoData')}
      </Text>
    );
  return (
    <VStack gap={3}>
      <HStack gap={2} wrap="wrap" justify="between">
        <Text type="label" weight="semibold">
          {t('usageDays')}
        </Text>
        <Text type="supporting" color="secondary">
          {days[0]?.label} – {days.at(-1)?.label} UTC
        </Text>
      </HStack>
      <Chart label={t('usageDailyTokens')} max={compact.format(peak)} total={counts.format(sum)}>
        <polyline
          points={days.map((d, i) => `${x(i)},${y(d.tokens)}`).join(' ')}
          stroke="var(--meca-blue)"
          strokeWidth={2}
          vectorEffect="non-scaling-stroke"
          fill="none"
          strokeLinejoin="round"
        />
        {days.map((d, i) => (
          <line
            key={d.id}
            x1={x(i)}
            x2={x(i)}
            y1={y(d.tokens)}
            y2={y(d.tokens) + 0.01}
            strokeWidth={5}
            strokeLinecap="round"
            vectorEffect="non-scaling-stroke"
            stroke="var(--meca-blue)"
          >
            <title>
              {d.label} · {counts.format(d.tokens)}
            </title>
          </line>
        ))}
      </Chart>
      {priced ? (
        <>
          <Chart
            label={t('usageDailyCost')}
            max={
              peakCost > 0 && peakCost < 0.001
                ? costAmount(peakCost)
                : `$${compact.format(peakCost)}`
            }
            total={costAmount(cost, estimated) + (partial ? '+' : '')}
          >
            {days.map((d, i) => {
              let base = 96;
              return (
                <g key={d.id}>
                  <title>
                    {d.label} · {d.amount} {d.charges}
                  </title>
                  {providers.map((p) => {
                    const height = peakCost > 0 ? ((p.amounts[i] ?? 0) * 92) / peakCost : 0;
                    base -= height;
                    return height > 0 ? (
                      <rect
                        key={p.name}
                        x={x(i) - 2}
                        y={base}
                        width={4}
                        height={height}
                        fill={p.color}
                      />
                    ) : null;
                  })}
                </g>
              );
            })}
          </Chart>
          {timeline}
          <HStack wrap="wrap" gap={3}>
            {providers.map((p) => (
              <HStack key={p.name} gap={1} align="center">
                <svg aria-hidden="true" width="10" height="10">
                  <rect width="10" height="10" rx="2" fill={p.color} />
                </svg>
                <Text type="supporting" data-content="value">
                  {p.name}
                </Text>
                <Text type="supporting" hasTabularNumbers weight="semibold">
                  {p.total}
                </Text>
              </HStack>
            ))}
          </HStack>
        </>
      ) : (
        <>
          {timeline}
          <Text type="supporting" color="secondary">
            {t('usageDailyCost')} · —
          </Text>
        </>
      )}
      {partial && !alreadyPartial && (
        <Text type="supporting" color="secondary">
          {t('usagePartial')}
        </Text>
      )}
      <Collapsible trigger={t('details')} defaultIsOpen={false}>
        <VStack gap={2}>
          <HStack justify="between" gap={2}>
            <Text type="supporting" color="secondary">
              {t('usageDay')}
            </Text>
            <Text type="supporting" color="secondary">
              {t('usageDailyTokens')}
            </Text>
            <Text type="supporting" color="secondary">
              {t('cost')}
            </Text>
          </HStack>
          {days.map((d) => (
            <VStack key={d.id} gap={0}>
              <HStack justify="between" gap={2} wrap="wrap">
                <Text type="supporting">{d.label}</Text>
                <Text type="supporting" hasTabularNumbers>
                  {counts.format(d.tokens)}
                </Text>
                <Text type="supporting" hasTabularNumbers>
                  {d.amount}
                </Text>
              </HStack>
              {!!d.charges && (
                <Text type="supporting" data-content="value" color="secondary">
                  {d.charges}
                </Text>
              )}
            </VStack>
          ))}
        </VStack>
      </Collapsible>
    </VStack>
  );
}
