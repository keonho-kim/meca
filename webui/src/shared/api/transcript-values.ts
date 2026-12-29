// Purpose: Validate bounded transcript payload values without copying response bodies.
// Pattern: Allocation-light transport assertions.
// Usage: The transcript parser validates message, notice and completion bodies here.
// Related: webui/src/shared/api/transcript.ts, api/meca/v1/events.proto.
import { failure } from '@/shared/lib/errors';

export function object(value: unknown): asserts value is Record<string, unknown> {
  if (!value || typeof value !== 'object' || Array.isArray(value))
    throw failure('invalid_response');
}
export function only(value: Record<string, unknown>, keys: readonly string[]) {
  if (Object.keys(value).some((key) => !keys.includes(key))) throw failure('invalid_response');
}
export function text(value: unknown, max = 1024 * 1024) {
  if (value !== undefined && (typeof value !== 'string' || value.length > max))
    throw failure('invalid_response');
}
export function integer(value: unknown, max = 9223372036854775807n) {
  if (
    value !== undefined &&
    (typeof value !== 'string' || !/^(0|[1-9]\d{0,19})$/.test(value) || BigInt(value) > max)
  )
    throw failure('invalid_response');
}
export function boolean(value: unknown) {
  if (value !== undefined && typeof value !== 'boolean') throw failure('invalid_response');
}
function nonnegative(value: unknown) {
  if (value !== undefined && (typeof value !== 'number' || !Number.isFinite(value) || value < 0))
    throw failure('invalid_response');
}
const tokenFields = [
  'input',
  'output',
  'cacheRead',
  'cacheWrite',
  'reasoning',
  'measuredInput',
  'measuredOutput',
  'inferenceCalls',
  'childCalls',
  'retryCalls',
  'compactCalls',
  'singleTokens',
  'teamTokens',
  'swarmTokens',
];
const chargeFields = [
  'cost',
  'inputUsd',
  'outputUsd',
  'cacheUsd',
  'compactUsd',
  'inferenceUsd',
  'childUsd',
  'retryUsd',
  'sessionTps',
];
const usageFields = [
  ...tokenFields,
  ...chargeFields,
  'costPartial',
  'costs',
  'sessions',
  'unavailableSessions',
  'trends',
];
function trends(value: unknown) {
  object(value);
  only(value, ['days', 'providers']);
  if (!Array.isArray(value.days) || value.days.length !== 14) throw failure('invalid_response');
  for (const day of value.days) {
    object(day);
    only(day, ['date', 'tokens', 'cost', 'partial', 'estimated']);
    if (
      typeof day.date !== 'string' ||
      !/^\d{4}-\d{2}-\d{2}$/.test(day.date) ||
      !Number.isFinite(Date.parse(day.date))
    )
      throw failure('invalid_response');
    integer(day.tokens);
    nonnegative(day.cost);
    boolean(day.partial);
    boolean(day.estimated);
  }
  if (value.providers === undefined) return;
  if (!Array.isArray(value.providers) || value.providers.length > 6)
    throw failure('invalid_response');
  for (const provider of value.providers) {
    object(provider);
    only(provider, ['provider', 'other', 'estimated', 'usd']);
    text(provider.provider, 512);
    boolean(provider.other);
    boolean(provider.estimated);
    if (!Array.isArray(provider.usd) || provider.usd.length !== value.days.length)
      throw failure('invalid_response');
    for (const usd of provider.usd) nonnegative(usd);
  }
}

export function usage(value: unknown) {
  if (value === undefined) return;
  object(value);
  only(value, usageFields);
  for (const name of tokenFields) integer(value[name]);
  for (const name of chargeFields) nonnegative(value[name]);
  boolean(value.costPartial);
  if (value.trends !== undefined) trends(value.trends);
  for (const count of [value.sessions, value.unavailableSessions]) {
    if (
      count !== undefined &&
      (typeof count !== 'number' || !Number.isSafeInteger(count) || count < 0)
    )
      throw failure('invalid_response');
  }
  if (value.costs !== undefined) {
    if (!Array.isArray(value.costs)) throw failure('invalid_response');
    for (const row of value.costs) {
      object(row);
      only(row, ['provider', 'model', 'usd', 'estimated']);
      text(row.provider, 512);
      text(row.model, 512);
      nonnegative(row.usd);
      boolean(row.estimated);
    }
  }
}
export function statistics(value: unknown) {
  if (value === undefined) return;
  object(value);
  only(value, [
    'concurrent',
    'elapsedMillis',
    'generationMillis',
    'activeMillis',
    'tps',
    'throughputTps',
    'averageTps',
    'activeCalls',
    'pendingUsage',
    'firstOutputMillis',
    'receivedBytes',
    'modelWaitMillis',
    'preparationMillis',
    'lastContext',
    'sessionUsage',
    'usage',
    'codeExecutions',
    'toolExecutions',
  ]);
  if (value.lastContext !== undefined) {
    const measurement = value.lastContext;
    object(measurement);
    only(measurement, ['input', 'window', 'compactThreshold', 'source']);
    integer(measurement.input);
    integer(measurement.window);
    integer(measurement.compactThreshold);
    text(measurement.source, 32);
  }
  boolean(value.concurrent);
  integer(value.elapsedMillis);
  integer(value.generationMillis);
  integer(value.codeExecutions);
  integer(value.toolExecutions);
  integer(value.activeMillis);
  integer(value.firstOutputMillis);
  integer(value.receivedBytes);
  integer(value.modelWaitMillis);
  integer(value.preparationMillis);
  nonnegative(value.tps);
  nonnegative(value.throughputTps);
  nonnegative(value.averageTps);
  for (const field of [value.activeCalls, value.pendingUsage]) {
    if (field !== undefined && (!Number.isSafeInteger(field) || Number(field) < 0))
      throw failure('invalid_response');
  }
  if (Number(value.pendingUsage ?? 0) > Number(value.activeCalls ?? 0))
    throw failure('invalid_response');
  usage(value.usage);
  usage(value.sessionUsage);
}
export function completion(value: unknown) {
  object(value);
  only(value, ['status', 'statistics']);
  if (!['COMPLETED', 'FAILED', 'INTERRUPTED', 'EXHAUSTED'].includes(String(value.status)))
    throw failure('invalid_response');
  statistics(value.statistics);
}
export function team(value: unknown) {
  if (value === undefined) return;
  object(value);
  only(value, [
    'replyTo',
    'replyAuthor',
    'forward',
    'forwardAuthor',
    'mentions',
    'basedOn',
    'paths',
    'contract',
    'revision',
  ]);
  integer(value.replyTo);
  integer(value.forward);
  text(value.forwardAuthor, 128);
  integer(value.basedOn);
  integer(value.revision);
  text(value.replyAuthor, 128);
  text(value.contract);
  for (const key of ['mentions', 'paths'])
    if (value[key] !== undefined) {
      const items = value[key];
      if (!Array.isArray(items) || items.length > 32) throw failure('invalid_response');
      for (const item of items) {
        if (typeof item !== 'string') throw failure('invalid_response');
        text(item, 4096);
      }
    }
}
export function message(value: unknown) {
  object(value);
  only(value, ['role', 'text', 'thinking', 'incomplete', 'images', 'team']);
  if (value.role !== 'assistant' && value.role !== 'user') throw failure('invalid_response');
  text(value.text);
  text(value.thinking);
  boolean(value.incomplete);
  team(value.team);
  if (value.images !== undefined) {
    if (!Array.isArray(value.images) || value.images.length > 8) throw failure('invalid_response');
    for (const image of value.images) {
      object(image);
      if (
        image.index !== undefined &&
        (!Number.isInteger(image.index) || Number(image.index) < 0 || Number(image.index) > 7)
      )
        throw failure('invalid_response');
    }
  }
}
export function notice(value: unknown) {
  object(value);
  only(value, ['code', 'skill']);
  if (
    !['RETRYING', 'COMPACTION_STARTED', 'COMPACTION_FINISHED', 'SKILL_READ'].includes(
      String(value.code)
    )
  )
    throw failure('invalid_response');
  if (value.code === 'SKILL_READ') {
    object(value.skill);
    only(value.skill, ['id', 'name', 'source', 'revision']);
    if (
      typeof value.skill.name !== 'string' ||
      !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(value.skill.name) ||
      value.skill.name.length > 64
    )
      throw failure('invalid_response');
    text(value.skill.id, 512);
    text(value.skill.source, 32);
    text(value.skill.revision, 64);
  } else if (value.skill !== undefined) throw failure('invalid_response');
}
