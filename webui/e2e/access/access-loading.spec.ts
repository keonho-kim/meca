// Purpose: Verify accessible progress while the workspace module is pending.
// Pattern: Controlled browser request.
// Usage: Run through the Playwright browser suite.
// Related: webui/e2e/fixture.ts, webui/e2e/access/browser-contracts.cross.spec.ts.
import { expect } from '@playwright/test';
import { authenticateBrowser, test } from '#e2e/fixture';

test('startup announces loading until the workspace is ready', async ({ page, server }) => {
  await authenticateBrowser(page, server);
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  await page.route('**/ui/assets/workspace-*.js', async (route) => {
    await held;
    await route.continue();
  });
  const loading = page.getByRole('status').filter({ hasText: '작업 공간을 준비하고 있습니다.' });
  try {
    await page.goto(`${server.url}/ui/`, { waitUntil: 'domcontentloaded' });
    await expect(loading).toBeVisible();
  } finally {
    release();
  }
  await expect(page.getByRole('tab', { name: '대화', exact: true })).toBeVisible();
  await expect(loading).toBeHidden();
});
