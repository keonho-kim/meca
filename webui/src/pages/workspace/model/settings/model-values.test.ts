// Purpose: Preserve model form parsing while using the smaller shared Zod implementation.
// Pattern: Boundary contracts for trimming, URL parsing and private credential limits.
// Usage: bun test src/pages/workspace/model/model-values.test.ts.
// Related: webui/src/pages/workspace/model/settings/model-values.ts, webui/src/pages/workspace/ui/settings/model-form.tsx.
import { expect, test } from 'bun:test';
import {
  modelConnection,
  modelSchema,
  restoredModel,
} from '@/pages/workspace/model/settings/model-values';

const valid = {
  provider: 'ollama',
  endpoint: 'http://127.0.0.1:11434',
  model: ' model-id ',
  credential: '',
  thinking: 'default',
  routing: 'standard',
  effort: '',
};
test('model forms keep their parsed ID and accept a bounded private API key', () => {
  expect(modelSchema.parse(valid).model).toBe('model-id');
  expect(modelSchema.safeParse({ ...valid, credential: 'k'.repeat(2048) }).success).toBe(true);
});

test('external models use stable references and cannot send direct credentials', () => {
  const value = {
    ...valid,
    provider: 'external',
    endpoint: '',
    externalApp: 'app',
    externalRef: 'chat',
    externalVersion: 'v1',
  };
  expect(modelSchema.safeParse(value).success).toBe(true);
  expect(modelConnection(value)).toEqual({ external: { app: 'app', ref: 'chat', version: 'v1' } });
  expect(modelSchema.safeParse({ ...value, credential: 'private' }).success).toBe(false);
  expect(modelSchema.safeParse({ ...value, externalRef: '' }).success).toBe(false);
  expect(
    restoredModel({ model: 'actual', external: { app: 'app', ref: 'chat', version: 'v1' } })
      .provider
  ).toBe('external');
});
test('invalid endpoints, blank model IDs and unsafe credential characters cannot reach a save', () => {
  for (const patch of [
    { endpoint: 'not a URL' },
    { endpoint: 'javascript:alert(1)' },
    { endpoint: 'mailto:private@example.com' },
    { provider: '' },
    { model: '  ' },
    { credential: 'k'.repeat(2049) },
    { credential: 'key\nvalue' },
    { credential: 'key\rvalue' },
    { credential: 'key\0value' },
  ])
    expect(modelSchema.safeParse({ ...valid, ...patch }).success).toBe(false);
});
