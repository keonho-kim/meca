// Purpose: Verify image islands, native hover removal and preview URL cleanup across drafts.
// Pattern: Browser-to-engine composer resource contracts.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/pages/workspace/ui/composer/composer.tsx, cmd/meca/ui_browser_test.go.

import { expect, type Page } from '@playwright/test';
import { connectBrowser, createInGroup, test } from '#e2e/fixture';

const png = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGMQMgn7DwAClAGcHVtGXwAAAABJRU5ErkJggg==',
  'base64'
);
test.beforeEach(async ({ page, server: fixture }) => {
  await page.addInitScript(() => {
    const create = URL.createObjectURL.bind(URL),
      revoke = URL.revokeObjectURL.bind(URL);
    const live = new Set<string>();
    let created = 0;
    Object.assign(window, { previewUsage: () => ({ live: live.size, created }) });
    URL.createObjectURL = (blob) => {
      const url = create(blob);
      live.add(url);
      created++;
      return url;
    };
    URL.revokeObjectURL = (url) => {
      live.delete(url);
      revoke(url);
    };
  });
  await connectBrowser(page, fixture);
  await createInGroup(page);
});
const usage = (page: Page) =>
  page.evaluate(() =>
    (window as unknown as { previewUsage: () => { live: number; created: number } }).previewUsage()
  );
async function attach(page: Page, count: number) {
  await page.locator('input[type=file]').setInputFiles(
    Array.from({ length: count }, (_, i) => ({
      name: `screen-${i + 1}.png`,
      mimeType: 'image/png',
      buffer: png,
    }))
  );
}
test('attached images can be removed by pointer and keyboard', async ({ page }) => {
  await attach(page, 2);
  const carousel = page.getByRole('region', { name: '첨부 이미지', exact: true });
  await expect(carousel).toBeVisible();
  await carousel.locator('[data-slot="composer-image"]').first().hover();
  const remove = carousel.getByRole('button', { name: /screen-1\.png/ });
  await expect(remove).toBeVisible();
  await remove.click();
  await expect(remove).toBeHidden();
  const next = carousel.getByRole('button', { name: /screen-2\.png/ });
  await next.focus();
  await expect(next).toBeVisible();
  await next.press('Enter');
  await expect(carousel).toBeHidden();
});
test('typing reuses previews and switching drafts releases inactive preview URLs', async ({
  page,
}) => {
  const conversation = page.url();
  await attach(page, 2);
  await expect.poll(() => usage(page)).toEqual({ live: 2, created: 2 });
  await page
    .getByRole('combobox', { name: '요청 입력', exact: true })
    .fill('Keep the image previews stable');
  expect(await usage(page)).toEqual({ live: 2, created: 2 });
  await createInGroup(page);
  await expect.poll(async () => (await usage(page)).live).toBe(0);
  await page.goBack();
  await page.waitForURL(conversation);
  await expect(
    page.getByRole('region', { name: '첨부 이미지', exact: true }).locator('.astryx-thumbnail')
  ).toHaveCount(2);
  await expect.poll(async () => (await usage(page)).live).toBe(2);
});
