// Purpose: Verify streamed reasoning, saved Markdown and completion during navigation.
// Pattern: Browser rendering contracts with controlled model output.
// Usage: Run through the Playwright browser suite.
// Related: webui/e2e/fixture.ts, cmd/meca/ui_provider_test.go, cmd/meca/ui_burst_provider_test.go.
import { expect } from '@playwright/test';
import { connectBrowser, create, rpc, send, test, transcriptViewport } from '#e2e/fixture';

test.beforeEach(async ({ page, server: fixture }) => {
  await connectBrowser(page, fixture);
});
test('thinking streams as Markdown and remains readable in saved history', async ({
  server: fixture,
  page,
}) => {
  await create(page);
  await send(page, 'THINKING_FIXTURE');
  const thinking = page.locator('[data-testid="thinking"]');
  await expect(thinking.getByRole('heading', { name: 'Plan', exact: true })).toBeVisible();
  await expect(thinking.locator('strong')).toHaveText('Inspect');
  await expect(thinking).toContainText('the workspace');
  await expect(page.getByRole('log')).toHaveAttribute('aria-busy', 'true');
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeVisible();
  await expect(page.locator('[data-testid="history-rows"]')).not.toContainText(
    'Completed: THINKING_FIXTURE'
  );
  await page.request.post(`${fixture.provider}/test/release-thinking`);
  await expect(page.locator('[data-testid="history-rows"]')).toContainText(
    'Completed: THINKING_FIXTURE'
  );
  await expect(page.locator('[data-testid="history-rows"] [data-testid="thinking"]')).toContainText(
    'and verify the result.'
  );
  await page.reload();
  await expect(page.locator('[data-testid="history-rows"] [data-testid="thinking"]')).toContainText(
    'and verify the result.'
  );
});

test('long live Markdown follows the newest output after durable history has settled', async ({
  server: fixture,
  page,
}) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await create(page);
  await send(page, 'LONG_STREAM_FIXTURE');
  const path = new URL(page.url()).pathname.split('/');
  await expect
    .poll(async () =>
      (
        await rpc(page, { history: { sessionId: path[5], limit: 32 } }, path[3])
      ).history?.items?.some((item) => item.message?.text === 'LONG_STREAM_FIXTURE')
    )
    .toBe(true);
  await expect(page.getByRole('log')).toContainText('LONG_STREAM_FIXTURE');
  await expect(page.locator('[data-testid="live-output"]')).toContainText('Fixture');
  const { scroller, gap } = transcriptViewport(page);
  await scroller.evaluate((el) => {
    el.scrollTop = el.scrollHeight;
  });
  await expect.poll(gap).toBeLessThan(30);
  await page.request.post(`${fixture.provider}/test/expand-stream`);
  await expect(page.locator('[data-testid="live-output"]')).toContainText('Streaming paragraph');
  await expect.poll(gap).toBeLessThan(30);
  await page.getByRole('button', { name: '작업 중지', exact: true }).click();
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeHidden();
});

test('completion and usage arrive while settings are open', async ({ server: fixture, page }) => {
  await create(page);
  await send(page, 'BURST_FIXTURE');
  await expect(page.locator('[data-testid="live-output"]')).toContainText('Burst ready.');
  await page.getByRole('button', { name: '설정', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  await expect(dialog).toBeVisible();
  await page.request.post(`${fixture.provider}/test/start-burst`);
  await expect(page.locator('[data-testid="completion-summary"]')).toContainText('입력 12,000');
  await expect(page.locator('[data-testid="completion-summary"]')).toContainText('출력 6,400');
  await expect(dialog).toBeVisible();
  await dialog.getByRole('button', { name: '닫기', exact: true }).click();
  await expect(page.locator('[data-testid="history-rows"]')).toContainText('Completed burst.');
});
