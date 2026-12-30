// Purpose: Verify STDIO argument boundaries and lossless MCP response paging.
// Pattern: MCP input and output contract tests.
// Usage: bun test src/pages/workspace/model/mcp.test.ts.
// Related: webui/src/pages/workspace/model/settings/mcp.ts.
import { expect, test } from 'bun:test';
import { argumentDraft, argumentValues, resultPage } from '@/pages/workspace/model/settings/mcp';

test('MCP inspection preserves large integers and Unicode across pages', () => {
  const raw = `${'{"id":9007199254740993,"text":"'.padEnd(16383, 'x')}😀한글"}`;
  const first = resultPage(raw, 0);
  const last = resultPage(raw, first.count - 1);
  expect(last.text.startsWith('😀')).toBe(true);
  expect(first.text + last.text).toBe(raw);
});

test('bulk STDIO arguments preserve multiline values and respect UTF-8 limits', () => {
  const args = ['', 'a\nb', '한'.repeat(1365)];
  expect(argumentValues(argumentDraft(args))).toEqual(args);
  expect(argumentValues(JSON.stringify(['한'.repeat(1366)]))).toBeUndefined();
  expect(argumentValues(JSON.stringify(Array(65).fill('')))).toBeUndefined();
});
