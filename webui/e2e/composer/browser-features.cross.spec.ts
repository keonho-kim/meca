// Purpose: Exercise bounded previews, large text input and worker serialization.
// Pattern: Native browser feature contracts over an isolated project and model fixture.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/shared/lib/image-preview/index.ts, webui/src/shared/api/json-body.ts.
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { connectBrowser, create, input, send, test } from '#e2e/fixture';

test('large command serialization uses a short-lived worker', async ({ page, server: fixture }) => {
  await connectBrowser(page, fixture);
  await create(page);
  const worker = page.waitForEvent('worker');
  await send(page, 'fixture '.repeat(35000));
  const active = await worker;
  expect(active.url()).toContain('json-encoder');
  await expect(input(page)).toHaveText('');
  await expect.poll(() => page.workers().length).toBe(0);
});

test('plain-text typing uses native edit ranges and preserves a large middle edit', async ({
  server: fixture,
  page,
}) => {
  await connectBrowser(page, fixture);
  await create(page);
  await input(page).fill('x'.repeat(300000));
  await input(page).evaluate((node) => {
    const original = InputEvent.prototype.getTargetRanges;
    Object.assign(window, { inputRangeReads: 0 });
    InputEvent.prototype.getTargetRanges = function () {
      Reflect.set(window, 'inputRangeReads', Number(Reflect.get(window, 'inputRangeReads')) + 1);
      return original.call(this);
    };
    if (!node.firstChild) throw Error('Plain input missing');
    const range = document.createRange();
    range.setStart(node.firstChild, 150000);
    range.collapse(true);
    const selection = getSelection();
    selection?.removeAllRanges();
    selection?.addRange(range);
  });
  await page.keyboard.press('a');
  expect(await input(page).evaluate((node) => node.textContent.slice(149999, 150002))).toBe('xax');
  expect(await page.evaluate(() => Reflect.get(window, 'inputRangeReads'))).toBeGreaterThan(0);
});

test('preview images use bounded derived pixels and release their URL when removed', async ({
  server: fixture,
  page,
}) => {
  await page.addInitScript(() => {
    const original = URL.revokeObjectURL.bind(URL);
    const values: string[] = [];
    Object.assign(window, { releasedPreviews: values });
    URL.revokeObjectURL = (url) => {
      values.push(url);
      original(url);
    };
  });
  await connectBrowser(page, fixture);
  await create(page);
  const bytes = await page.evaluate(async () => {
    const canvas = document.createElement('canvas');
    canvas.width = 2048;
    canvas.height = 1024;
    const context = canvas.getContext('2d');
    if (!context) throw Error('Canvas unavailable');
    context.fillStyle = '#123456';
    context.fillRect(0, 0, canvas.width, canvas.height);
    const blob = await new Promise<Blob>((resolve) =>
      canvas.toBlob((value) => {
        if (value) resolve(value);
      })
    );
    return Array.from(new Uint8Array(await blob.arrayBuffer()));
  });
  await page.locator('input[type=file]').setInputFiles({
    name: 'preview-fixture.png',
    mimeType: 'image/png',
    buffer: Buffer.from(bytes),
  });
  const image = page.locator('[data-slot="composer-image"] img');
  await expect(image).toHaveCount(1);
  await expect
    .poll(() => image.evaluate((node) => (node as HTMLImageElement).naturalWidth))
    .toBe(256);
  const url = await image.getAttribute('src');
  await page.locator('[data-slot="composer-image"]').hover();
  await page.getByRole('button', { name: /preview-fixture.png.*제거/ }).click();
  await expect(image).toHaveCount(0);
  expect(
    await page.evaluate(
      (url) =>
        (window as unknown as { releasedPreviews: string[] }).releasedPreviews.includes(url ?? ''),
      url
    )
  ).toBe(true);
});

test('only Alt+V reads clipboard images directly and native paste stays available', async ({
  server: fixture,
  page,
}) => {
  const bytes = (await readFile(join(fixture.home, 'fixture.png'))).toString('base64');
  await page.addInitScript((bytes) => {
    const image = new Blob([Uint8Array.from(atob(bytes), (c) => c.charCodeAt(0))], {
      type: 'image/png',
    });
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { read: async () => [{ types: ['image/png'], getType: async () => image }] },
    });
    Object.defineProperty(navigator, 'platform', { configurable: true, value: 'MacIntel' });
  }, bytes);
  await connectBrowser(page, fixture);
  await create(page);
  await input(page).focus();
  await page.keyboard.press('Alt+KeyV');
  await expect(page.getByRole('group', { name: /^clipboard-1\.png/ })).toHaveCount(1);
  const nativePaste = await input(page).evaluate((editor) =>
    [{ ctrlKey: true }, { ctrlKey: true, shiftKey: true }, { metaKey: true }].every((modifiers) =>
      editor.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'v',
          code: 'KeyV',
          bubbles: true,
          cancelable: true,
          ...modifiers,
        })
      )
    )
  );
  expect(nativePaste).toBe(true);
  await expect(page.getByRole('group', { name: /^clipboard-1\.png/ })).toHaveCount(1);
  await expect(page.getByRole('button', { name: '전송', exact: true })).toBeEnabled();
});
