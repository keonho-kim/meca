// Purpose: Align daily token totals and absolute provider costs on the same 14 UTC dates.
// Pattern: Aligned daily columns with equivalent daily values available as text.
// Usage: The usage panel passes the validated, server-aggregated series.
// Related: internal/serverapi/state_values.go, webui/src/pages/workspace/ui/usage/usage-dashboard.tsx.
import { Collapsible } from '@astryxdesign/core/Collapsible';
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { measurementFormatters } from '@/pages/workspace/ui/chat/format-statistics';
import { Chart, DayColumn, LinePoint } from '@/pages/workspace/ui/usage/usage-chart';
import type { StatisticsJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

type Trends = NonNullable<NonNullable<StatisticsJson['usage']>['trends']>;
const series = ['teal', 'violet', 'amber', 'rose'];
export function providerColor(index: number) {
  return series[index] ?? 'neutral';
}

export function UsageTrends({
  trends,
  alreadyPartial,
  unavailable,
}: {
  trends: Trends;
  alreadyPartial?: boolean;
  unavailable: boolean;
}) {
  const t = useLocale();
  const locale = useAstryxLocale();
  const { costAmount, dayAmount } = measurementFormatters(locale);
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
  const estimated = trends.days?.some((d) => d.estimated);
  const days = (trends.days ?? []).map((day, i) => {
    const price = typeof day.cost === 'number' ? day.cost : undefined;
    return {
      id: day.date,
      label: dates.format(Date.parse(day.date ?? '')),
      tokens: Number(day.tokens ?? 0),
      cost: price,
      partial: day.partial,
      amount: dayAmount(day, unavailable),
      charges: providers
        .filter((p) => p.amounts[i])
        .map((p) => `${p.name} ${costAmount(p.amounts[i] ?? 0, day.estimated && p.estimated)}`)
        .join(' · '),
    };
  });
  const peak = Math.max(...days.map((d) => d.tokens));
  const peakCost = Math.max(...days.map((d) => d.cost ?? 0));
  const priced = days.some((d) => d.cost !== undefined);
  const partial = unavailable || days.some((d) => d.partial);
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
  const levels = days.map((d) => 4 + (92 * d.tokens) / Math.max(1, peak));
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
        {days.map((day, i) => (
          <LinePoint
            key={day.id}
            level={levels[i] ?? 0}
            next={levels[i + 1]}
            title={`${day.label} · ${counts.format(day.tokens)}`}
          />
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
            {days.map((d, i) => (
              <DayColumn key={d.id} title={`${d.label} · ${d.amount} ${d.charges}`}>
                <VStack data-slot="usage-bar" gap={0}>
                  {providers.map((p) => {
                    const usd = p.amounts[i] ?? 0;
                    return usd && peakCost ? (
                      <HStack
                        key={p.name}
                        height={`${(100 * usd) / peakCost}%`}
                        data-slot="usage-fill"
                        data-series={p.color}
                      />
                    ) : null;
                  })}
                </VStack>
              </DayColumn>
            ))}
          </Chart>
          {timeline}
          <HStack wrap="wrap" gap={3}>
            {providers.map((p) => (
              <HStack key={p.name} gap={1} align="center">
                <HStack aria-hidden="true" data-slot="usage-swatch" data-series={p.color} />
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
      {priced && partial && !alreadyPartial && (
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
