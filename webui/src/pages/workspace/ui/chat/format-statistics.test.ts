// Purpose: Verify numeric-only completion telemetry and measured throughput for zero output.
// Pattern: Deterministic presentation regression test.
// Usage: bun test src/pages/workspace/ui/chat/format-statistics.test.ts.
// Related: webui/src/pages/workspace/ui/chat/format-statistics.ts, internal/tui/transcript/run_summary.go.
import { expect, test } from 'bun:test';
import { measurementFormatters } from '@/pages/workspace/ui/chat/format-statistics';

const { completionMeasurements, throughput, tokenSummary } = measurementFormatters('en');

test('completed measurements report zero TPS when generation took time without output', () => {
  const rate = throughput(0);
  expect(rate).toBe('0.0 tok/s');
});

test('the latest model input has a separate denominator from billed usage', () => {
  const stats = {
    usage: { input: '10000000' },
    lastContext: { input: '125000', window: '1000000', source: 'usage' },
  };
  const text = completionMeasurements(stats, (key) => key).join(' ');
  expect(text).toContain('10,000,000');
  expect(text).toContain('12.5%');
  expect(measurementFormatters('en').contextSummary({ usage: stats.usage })).toBe('');
});

test('partial charges remain visible and missing rates are not guessed', () => {
  expect(tokenSummary({ cost: 0.0000001, costPartial: true }, (key) => key).join(' ')).toContain(
    '<$0.000001+'
  );
  expect(
    completionMeasurements(
      { generationMillis: '1000', usage: { output: '15' } },
      (key) => key
    ).join(' ')
  ).not.toContain('tok/s');
});

test('large counts retain int64 precision and use readable grouping', () => {
  const parts = tokenSummary({ input: '9223372036854775807', output: '1234567' }, (key) => key);
  expect(parts.join(' ')).toContain('9,223,372,036,854,775,807');
  expect(parts.join(' ')).toContain('1,234,567');
  expect(throughput(1200)).toBe('1,200.0 tok/s');
});

test('numeric statistics never echo arbitrary API strings', () => {
  const text = completionMeasurements(
    {
      elapsedMillis: 'untrusted elapsed narrative',
      generationMillis: '1000',
      usage: { input: 'AGENT_RESPONSE', output: 'ANOTHER_RESPONSE', cost: Infinity },
    },
    () => '소요 시간'
  ).join(' ');
  expect(text).not.toContain('AGENT_RESPONSE');
  expect(text).not.toContain('ANOTHER_RESPONSE');
  expect(text).not.toContain('narrative');
  expect(text).not.toContain('Infinity');
});

test('locale changes update numeric separators without losing integer precision', () => {
  const german = measurementFormatters('de-DE');
  expect(
    german.tokenSummary({ input: '9223372036854775807', cost: 1.25 }, (key) => key).join(' ')
  ).toContain('9.223.372.036.854.775.807');
  expect(german.throughput(1200)).toBe('1.200,0 tok/s');
  expect(german.memory(1048576 * 12.5)).toBe('12,5 MiB');
  const french = measurementFormatters('fr-FR').tokenSummary({ cost: 1.25 }, (key) => key);
  expect(french.join(' ')).toContain('1,25');
  expect(french.join(' ')).toContain('$');
});

test('inference and compaction split the total while child retries remain subsets', () => {
  const usage = {
    cost: 1.25,
    inferenceCalls: '4',
    inferenceUsd: 1,
    compactCalls: '1',
    compactUsd: 0.25,
    childCalls: '2',
    childUsd: 0.5,
    retryCalls: '1',
    retryUsd: 0.1,
  };
  const details = measurementFormatters('en').usageDetails(usage, (key) => key);
  const amountFor = (key: string) => details.find((line) => line.includes(key));
  expect(amountFor('usageInference')).toContain('$1');
  expect(amountFor('swarmCompacting')).toContain('$0.25');
  expect(amountFor('usageChildren')).toContain('$0.5');
  expect(amountFor('usageRetries')).toContain('$0.1');
  expect(tokenSummary(usage, (key) => key).join(' ')).toContain('$1.25');
});

test('daily charges distinguish inactivity, missing prices and partial estimates', () => {
  const { dayAmount } = measurementFormatters('en');
  expect(dayAmount({})).toBe('$0');
  expect(dayAmount({ tokens: '10', cost: 0 })).toBe('$0');
  expect(dayAmount({ partial: true })).toBe('—');
  expect(dayAmount({ cost: 0.25, estimated: true, partial: true })).toBe('≈$0.25+');
  expect(dayAmount({ cost: 0.25 }, true)).toBe('$0.25+');
});
