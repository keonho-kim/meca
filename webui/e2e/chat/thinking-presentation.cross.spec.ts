// Purpose: Verify live reasoning, manual disclosure and recovery from saved history.
// Pattern: Controlled streaming provider and browser interactions.
// Usage: Run the thinking presentation spec against the embedded UI.
// Related: webui/src/pages/workspace/ui/chat/thinking.tsx, cmd/meca/ui_provider_test.go.
import { expect } from '@playwright/test';
import { connectBrowser, create, send, test } from '#e2e/fixture';

// The final line may start a table while streaming. It is literal text once the answer begins.
const thinkingTail = /ORDER_REASONING_END \[TODO\]\s*\| first \| second \|/;

test('tool reasoning can be reopened and survives reload @smoke', async ({ page, server }) => {
  await connectBrowser(page, server);
  await create(page);
  await send(page, 'TOOL_CYCLE_FIXTURE THINKING_ORDER_FIXTURE');
  const initial = page.locator('[data-testid="live-output"] [data-testid="thinking"]');
  await expect(initial).toContainText('Stable initial tool reasoning');
  await page.request.post(`${server.provider}/test/start-tool`);
  const current = page
    .locator('[data-testid="live-output"] [data-testid="response-content"]')
    .last();
  await expect(current.locator(':scope > .astryx-markdown')).toContainText('Intermediate response');
  await expect(current.locator('[data-testid="thinking"] .astryx-markdown')).toContainText(
    thinkingTail
  );
  const toggle = current.getByRole('button', { name: '추론', exact: true });
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await toggle.focus();
  await page.keyboard.press('Space');
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await expect(current.locator('[data-testid="thinking"] .astryx-markdown')).toHaveCount(0);
  await page.keyboard.press('Enter');
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(current.locator('[data-testid="thinking"] .astryx-markdown')).toContainText(
    thinkingTail
  );
  await expect(current.locator(':scope > .astryx-markdown')).toContainText('Intermediate response');
  await page.request.post(`${server.provider}/test/finish-tool`);
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeHidden();
  await expect(page.locator('[data-testid="history-rows"]')).toContainText(
    'Final tool-cycle answer.'
  );
  await expect(
    page.locator('[data-testid="history-rows"] [data-testid="thinking"]').last().getByRole('button')
  ).toHaveAttribute('aria-expanded', 'true');
  await page.reload();
  await expect(page.locator('[data-testid="history-rows"]')).toContainText(
    'Final tool-cycle answer.'
  );
  await expect(
    page.locator('[data-testid="history-rows"] [data-testid="thinking"]').last()
  ).toContainText(thinkingTail);
});

test('manually collapsed reasoning stays complete after reopening and reconnecting', async ({
  page,
  server,
}) => {
  await connectBrowser(page, server);
  await create(page);
  await send(page, 'THINKING_FIXTURE HOLD_FIXTURE');
  const current = page.locator('[data-testid="live-output"] [data-testid="response-content"]');
  await expect(current.locator('[data-testid="thinking"] .astryx-markdown')).toContainText(
    'the workspace'
  );
  const toggle = current.getByRole('button', { name: '추론', exact: true });
  await toggle.focus();
  await page.keyboard.press('Space');
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await page.request.post(`${server.provider}/test/release-thinking`);
  await expect(current.locator(':scope > .astryx-markdown')).toContainText('Fixture');
  await expect(current.locator('[data-testid="thinking"] .astryx-markdown')).toHaveCount(0);
  await toggle.focus();
  await page.keyboard.press('Enter');
  await expect(current.locator('[data-testid="thinking"] .astryx-markdown')).toContainText(
    'and verify the result. [TODO]'
  );
  await expect(current.locator(':scope > .astryx-markdown')).toContainText('Fixture');
  await page.reload();
  await expect(current.locator(':scope > .astryx-markdown')).toContainText('Fixture');
  await expect(current.locator('[data-testid="thinking"] .astryx-markdown')).toContainText(
    'and verify the result. [TODO]'
  );
  await page.getByRole('button', { name: '작업 중지', exact: true }).click();
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeHidden();
  await expect(page.locator('[data-testid="history-rows"]')).toContainText(
    'and verify the result.'
  );
});
