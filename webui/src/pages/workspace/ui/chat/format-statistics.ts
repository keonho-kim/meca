// Purpose: Format precise execution measurements using the active interface locale.
// Pattern: Bounded locale-keyed presentation resources with page-lifetime Intl reuse.
// Usage: Completion rows and composer status share a page cache capped by the supported locale count.
// Related: webui/src/pages/workspace/ui/chat/completion-row.tsx, webui/src/pages/workspace/ui/composer/execution-status.tsx.
import type { StatisticsJson } from '@/shared/api';
import { languages, type useLocale } from '@/shared/i18n';

type Translate = ReturnType<typeof useLocale>;

const formatters = new Map<string, ReturnType<typeof createMeasurementFormatters>>();

export function measurementFormatters(locale: string) {
  const cached = formatters.get(locale);
  if (cached) return cached;
  const value = createMeasurementFormatters(locale);
  // Arbitrary valid Intl locales remain accepted without unbounded page retention.
  if (formatters.size >= languages.length) {
    const oldest = formatters.keys().next();
    if (!oldest.done) formatters.delete(oldest.value);
  }
  formatters.set(locale, value);
  return value;
}

function createMeasurementFormatters(locale: string) {
  const counts = new Intl.NumberFormat(locale);
  const rates = new Intl.NumberFormat(locale, {
    minimumFractionDigits: 1,
    maximumFractionDigits: 1,
  });
  const decimals = new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  });
  const dollars = new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'USD',
    currencyDisplay: 'narrowSymbol',
    minimumFractionDigits: 0,
    maximumFractionDigits: 6,
  });
  const displayCount = (value: unknown) => {
    const parsed = count(value);
    return parsed === undefined ? '—' : counts.format(BigInt(parsed));
  };
  const costAmount = (usd: number, estimated = false) => {
    if (!Number.isFinite(usd) || usd < 0) return '—';
    const amount = usd > 0 && usd < 0.000001 ? `<${dollars.format(0.000001)}` : dollars.format(usd);
    return estimated ? `≈${amount}` : amount;
  };
  const tokenSummary = (usage: StatisticsJson['usage'], t: Translate) => {
    const parts = [
      `${t('inputTokens')} ${usage ? displayCount(usage.input) : '—'}`,
      `${t('outputTokens')} ${usage ? displayCount(usage.output) : '—'}`,
    ];
    if (typeof usage?.cost === 'number' && Number.isFinite(usage.cost) && usage.cost >= 0) {
      const amount = costAmount(
        usage.cost,
        usage.costs?.some((row) => row.estimated)
      );
      parts.push(`${t('cost')} ${amount}${usage.costPartial ? '+' : ''}`);
    }
    return parts;
  };
  const throughput = (stats: StatisticsJson | undefined | null) => {
    const rate = stats?.tps;
    return typeof rate === 'number' && Number.isFinite(rate) && rate >= 0
      ? `${rates.format(rate)} tok/s`
      : '';
  };
  return {
    tokenSummary,
    costAmount,
    throughput,
    memory: (bytes: number) =>
      bytes >= 1073741824
        ? `${decimals.format(bytes / 1073741824)} GiB`
        : `${rates.format(bytes / 1048576)} MiB`,
    completionMeasurements: (stats: StatisticsJson, t: Translate) =>
      [
        `${t('workedFor')} ${duration(Number(stats.elapsedMillis ?? 0))}`,
        ...tokenSummary(stats.usage, t),
        throughput(stats),
      ].filter(Boolean),
  };
}

export function duration(millis: number) {
  const seconds = Number.isFinite(millis) ? Math.max(0, Math.floor(millis / 1000)) : 0;
  return [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60, seconds % 60]
    .map((value) => String(value).padStart(2, '0'))
    .join(':');
}

function count(value: unknown) {
  if (value === undefined) return '0';
  if (
    typeof value !== 'string' ||
    !/^(0|[1-9]\d{0,18})$/.test(value) ||
    BigInt(value) > 9223372036854775807n
  )
    return undefined;
  return value;
}
