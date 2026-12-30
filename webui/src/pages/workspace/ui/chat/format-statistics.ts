// Purpose: Format precise execution measurements using the active interface locale.
// Pattern: Bounded locale-keyed presentation resources with page-lifetime Intl reuse.
// Usage: Completion rows and composer status share a page cache capped by the supported locale count.
// Related: webui/src/pages/workspace/ui/chat/completion-row.tsx, webui/src/pages/workspace/ui/composer/execution-status.tsx.
import type { StatisticsJson } from '@/shared/api';
import { languages, type useLocale } from '@/shared/i18n';

type Trends = NonNullable<NonNullable<StatisticsJson['usage']>['trends']>;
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
  const percent = new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 1 });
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
  const usageDetails = (u: StatisticsJson['usage'], t: Translate) => {
    if (!u) return [];
    const measured = BigInt(u.measuredOutput ?? 0);
    const reasoning = BigInt(u.reasoning ?? 0);
    const plain = BigInt(u.input ?? 0) - BigInt(u.cacheRead ?? 0) - BigInt(u.cacheWrite ?? 0);
    const parts = [];
    if (u.input && u.input !== '0') {
      const complete = u.measuredInput === u.input && plain >= 0n;
      const hit = complete ? percent.format(Number(u.cacheRead ?? 0) / Number(u.input)) : '—';
      parts.push(`${t('usagePlain')} ${complete ? counts.format(plain) : '—'}`);
      parts.push(`${t('cacheHitRate')} ${hit}`);
      if (complete)
        parts.push(
          `${t('usageCache')} ↓ ${displayCount(u.cacheRead ?? '0')} ↑ ${displayCount(u.cacheWrite ?? '0')}`
        );
    }
    if (measured > 0n)
      parts.push(
        `${t('usageReasoning')} ${counts.format(reasoning)} · ${t('usageOther')} ${counts.format(measured - reasoning)}`
      );
    if (u.singleTokens || u.teamTokens || u.swarmTokens)
      parts.push(
        `Single ${displayCount(u.singleTokens ?? '0')} · Team ${displayCount(u.teamTokens ?? '0')} · Swarm ${displayCount(u.swarmTokens ?? '0')}`
      );
    const estimated = u.costs?.some((row) => row.estimated);
    const appendCalls = (
      label: string,
      calls?: string,
      usd?: NonNullable<StatisticsJson['usage']>['cost']
    ) => {
      if (!calls || calls === '0') return;
      const charge =
        typeof usd === 'number' && Number.isFinite(usd) && usd > 0
          ? ` · ${costAmount(usd, estimated)}`
          : '';
      parts.push(`${label} ×${displayCount(calls)}${charge}`);
    };
    appendCalls(t('usageInference'), u.inferenceCalls, u.inferenceUsd);
    appendCalls(t('swarmCompacting'), u.compactCalls, u.compactUsd);
    appendCalls(t('usageChildren'), u.childCalls, u.childUsd);
    appendCalls(t('usageRetries'), u.retryCalls, u.retryUsd);
    if (u.inputUsd || u.cacheUsd || u.outputUsd)
      parts.push(
        `${t('inputTokens')} ${costAmount(Number(u.inputUsd ?? 0), true)} · ${t('usageCache')} ${costAmount(Number(u.cacheUsd ?? 0), true)} · ${t('outputTokens')} ${costAmount(Number(u.outputUsd ?? 0), true)}`
      );
    return parts;
  };
  const contextSummary = (stats: StatisticsJson | undefined | null, detail = false) => {
    const context = stats?.lastContext;
    const window = Number(context?.window ?? 0);
    if (!context || window <= 0) return '';
    const sign = context.source === 'estimate' ? '≈' : '';
    const share = percent.format(Number(context.input ?? 0) / window);
    const tokens = detail
      ? ` (${displayCount(context.input)} / ${displayCount(context.window)})`
      : '';
    return `CTX ${sign}${share}${tokens}`;
  };
  const throughput = (rate: StatisticsJson['tps']) => {
    return typeof rate === 'number' && Number.isFinite(rate) && rate >= 0
      ? `${rates.format(rate)} tok/s`
      : '';
  };
  return {
    tokenSummary,
    contextSummary,
    usageDetails,
    costAmount,
    // An empty day has no charge. Unpriced work cannot be reported as free.
    dayAmount(day: NonNullable<Trends['days']>[number], unavailable = false) {
      const partial = day.partial || unavailable;
      if (typeof day.cost !== 'number')
        return partial || Number(day.tokens) > 0 ? '—' : costAmount(0);
      return costAmount(day.cost, day.estimated) + (partial ? '+' : '');
    },
    throughput,
    transferSize: (bytes: number) =>
      bytes < 1024 ? `${counts.format(bytes)} B` : `${rates.format(bytes / 1024)} KiB`,
    cacheRate: (cached: number, input: number) => percent.format(cached / input),
    memory: (bytes: number) =>
      bytes >= 1073741824
        ? `${decimals.format(bytes / 1073741824)} GiB`
        : `${rates.format(bytes / 1048576)} MiB`,
    completionMeasurements: (stats: StatisticsJson, t: Translate) =>
      [
        `${t('workedFor')} ${duration(Number(stats.elapsedMillis ?? 0))}`,
        ...tokenSummary(stats.usage, t),
        contextSummary(stats, true),
        throughput(stats.tps),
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
