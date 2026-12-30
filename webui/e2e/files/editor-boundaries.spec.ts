// Purpose: Verify byte admission, IME transactions and bounded large-document browser editing.
// Pattern: Native editor regression contracts against the isolated engine fixture.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/shared/ui/code-editor/index.tsx, webui/patches/react-simple-code-editor@0.14.1.patch.

import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { atEnd, large, openEditor, prepareFiles, source } from '#e2e/editor';
import { test } from '#e2e/fixture';

const limit = 2 * 1024 * 1024;
const modifier = process.platform === 'darwin' ? 'Meta' : 'Control';

test('two-MiB edits save successfully and excess paste leaves text and undo intact', async ({
  server: fixture,
  page,
}) => {
  await prepareFiles(page, fixture, { 'boundary-limit.txt': 'x'.repeat(limit - 1) });
  const input = await openEditor(page, 'boundary-limit.txt');
  const rejected = await input.evaluate((element) => {
    const textarea = element as HTMLTextAreaElement;
    const before = textarea.value;
    textarea.setSelectionRange(0, before.length);
    const paste = (text: string) => {
      const data = new DataTransfer();
      data.setData('text/plain', text);
      const event = new ClipboardEvent('paste', {
        bubbles: true,
        cancelable: true,
        clipboardData: data,
      });
      return !textarea.dispatchEvent(event);
    };
    return {
      ascii: paste('x'.repeat(2 * 1024 * 1024 + 1)),
      utf8: paste('한'.repeat(Math.floor((2 * 1024 * 1024) / 3) + 1)),
      unchanged: textarea.value === before,
    };
  });
  expect(rejected).toEqual({ ascii: true, utf8: true, unchanged: true });
  await atEnd(input);
  await input.pressSequentially('x');
  expect(await input.evaluate((element) => (element as HTMLTextAreaElement).value.length)).toBe(
    limit
  );
  await input.press(`${modifier}+z`);
  expect(await input.evaluate((element) => (element as HTMLTextAreaElement).value.length)).toBe(
    limit - 1
  );
  await input.press(`${modifier}+Shift+z`);
  await page.getByRole('button', { name: '저장', exact: true }).click();
  await expect(page.getByRole('button', { name: '저장', exact: true })).toBeDisabled();
  await expect
    .poll(async () => (await readFile(join(fixture.projectA, 'boundary-limit.txt'))).length)
    .toBe(limit);
});

test('one completed Korean composition is one undo operation', async ({
  server: fixture,
  page,
}) => {
  await prepareFiles(page, fixture, { 'boundary-ime.js': source });
  const input = await openEditor(page, 'boundary-ime.js');
  const native = await page.context().newCDPSession(page);
  try {
    await atEnd(input);
    for (const text of ['ㅎ', '하'])
      await native.send('Input.imeSetComposition', { text, selectionStart: 1, selectionEnd: 1 });
    await native.send('Input.insertText', { text: '한' });
    await expect(input).toHaveValue(`${source}한`);
    await input.press(`${modifier}+z`);
    await expect(input).toHaveValue(source);
    await input.press(`${modifier}+Shift+z`);
    await expect(input).toHaveValue(`${source}한`);
  } finally {
    await native.detach();
  }
});

test('crossing the syntax budget preserves focus and undo', async ({ server: fixture, page }) => {
  await prepareFiles(page, fixture, { 'boundary-mode.js': `// ${'x'.repeat(96)}\n`.repeat(655) });
  const input = await openEditor(page, 'boundary-mode.js');
  const initial = await input.inputValue();
  const suffix = 'x'.repeat(50);
  await atEnd(input);
  await input.pressSequentially(suffix);
  await expect(input).toBeFocused();
  await expect(input).toHaveValue(initial + suffix);
  await input.press(`${modifier}+z`);
  await expect(input).toHaveValue(initial);
});

test('switching documents releases syntax ranges when leaving the highlighted editor', async ({
  server: fixture,
  page,
}) => {
  await prepareFiles(page, fixture, { 'boundary-ime.js': source, 'boundary-large.txt': large });
  await openEditor(page, 'boundary-ime.js');
  await expect
    .poll(() => page.evaluate(() => CSS.highlights.get('astryx-keyword')?.size ?? 0))
    .toBeGreaterThan(0);
  await openEditor(page, 'boundary-large.txt');
  await expect
    .poll(() =>
      page.evaluate(() =>
        [...CSS.highlights.values()].reduce((total, ranges) => total + ranges.size, 0)
      )
    )
    .toBe(0);
});

test('Preview reads preserve the current typing group', async ({ server: fixture, page }) => {
  await prepareFiles(page, fixture);
  const input = await openEditor(page, 'README.md');
  const initial = await input.inputValue();
  await atEnd(input);
  await input.pressSequentially('alpha');
  await page.getByRole('radio', { name: '미리보기', exact: true }).click();
  await page.getByRole('radio', { name: '원문', exact: true }).click();
  await atEnd(input);
  await input.pressSequentially('beta');
  await input.press(`${modifier}+z`);
  await expect(input).toHaveValue(initial);
});
