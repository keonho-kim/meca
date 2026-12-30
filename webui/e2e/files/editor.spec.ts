// Purpose: Verify literal source editing, undo, redo and delayed saves.
// Pattern: Browser-to-engine editor replacement contracts.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/shared/ui/code-editor/index.tsx, webui/src/shared/ui/code-editor/syntax.ts.

import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { atEnd, large, openEditor, prepareFiles, source } from '#e2e/editor';
import { test } from '#e2e/fixture';

test('the first word edit supports undo and redo', async ({ server: fixture, page }) => {
  await prepareFiles(page, fixture, { 'editor-word.js': source });
  const editor = await openEditor(page, 'editor-word.js');
  await expect(editor).toHaveValue(source);
  await atEnd(editor);
  await editor.pressSequentially('X');
  await expect(editor).toHaveValue(`${source}X`);
  const modifier = process.platform === 'darwin' ? 'Meta' : 'Control';
  await editor.press(`${modifier}+z`);
  await expect(editor).toHaveValue(source);
  await editor.press(`${modifier}+Shift+z`);
  await expect(editor).toHaveValue(`${source}X`);
});
test('HTML source is literal and IME Enter is left to the browser', async ({
  server: fixture,
  page,
}) => {
  await prepareFiles(page, fixture, {
    'editor-literal.html': '<img src=x onerror="document.body.dataset.editorInjected=1">',
  });
  const editor = await openEditor(page, 'editor-literal.html');
  await expect(editor).toHaveValue(/<img src=x onerror=/);
  await expect(page.locator('[data-editor-mode] img')).toHaveCount(0);
  expect(await page.evaluate(() => document.body.dataset.editorInjected)).toBeUndefined();
  const result = await editor.evaluate((element) => {
    const input = element as HTMLTextAreaElement;
    const before = input.value;
    const allowed = input.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Enter',
        keyCode: 229,
        isComposing: true,
        bubbles: true,
        cancelable: true,
      })
    );
    return { allowed, unchanged: before === input.value };
  });
  expect(result).toEqual({ allowed: true, unchanged: true });
});
test('edits made while a save reply is delayed remain dirty', { tag: '@smoke' }, async ({
  page,
  server: fixture,
}) => {
  await prepareFiles(page, fixture, { 'editor-save.js': source });
  const editor = await openEditor(page, 'editor-save.js');
  await editor.fill('const saved = 1;');
  const { promise: saved, resolve: applied } = Promise.withResolvers<void>();
  const { promise: delayed, resolve: release } = Promise.withResolvers<void>();
  await page.route('**/v1/command', async (route) => {
    if (!route.request().postDataJSON()?.editorSave) {
      await route.continue();
      return;
    }
    const response = await route.fetch();
    applied();
    await delayed;
    await route.fulfill({ response });
  });
  try {
    await page.getByRole('button', { name: '저장', exact: true }).click();
    await saved;
    await atEnd(editor);
    await editor.pressSequentially(' // later');
    release();
    await expect(page.getByRole('button', { name: '저장', exact: true })).toBeEnabled();
    await expect(editor).toHaveValue('const saved = 1; // later');
    expect(await readFile(join(fixture.projectA, 'editor-save.js'), 'utf8')).toBe(
      'const saved = 1;'
    );
  } finally {
    release();
    await page.unroute('**/v1/command');
  }
});
test('undo restores the full contents of a many-line file', async ({ server: fixture, page }) => {
  await prepareFiles(page, fixture, { 'editor-large.ts': large });
  const editor = await openEditor(page, 'editor-large.ts');
  await expect(editor).toHaveValue(large);
  await atEnd(editor);
  await editor.pressSequentially('X');
  await expect(editor).toHaveValue(`${large}X`);
  const modifier = process.platform === 'darwin' ? 'Meta' : 'Control';
  await editor.press(`${modifier}+z`);
  await expect(editor).toHaveValue(large);
});
