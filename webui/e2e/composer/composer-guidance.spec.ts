// Purpose: Verify the send shortcut help can be opened and dismissed without losing text.
// Pattern: Browser interaction and accessible keyboard-hint contract.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/pages/workspace/ui/composer/send-hint.tsx, webui/e2e/fixture.ts.
import { expect } from '@playwright/test';
import { input, openChat, test } from '#e2e/fixture';

test('the send tooltip separates send, steer and queue with native key badges', async ({
  server: fixture,
  page,
}) => {
  await openChat(page, fixture);
  await input(page).fill('Shortcut guidance');
  const send = page
    .locator('[data-testid="composer"]')
    .getByRole('button', { name: '전송', exact: true });
  await expect(send).toBeEnabled();
  await page.keyboard.press('Tab');
  await send.focus();
  const tooltip = page.getByRole('tooltip').filter({ hasText: '대기열에 추가' });
  await expect(tooltip).toBeVisible();
  for (const action of ['전송', '방향 수정', '대기열에 추가']) {
    await expect(tooltip).toContainText(action);
  }
  await expect(tooltip.getByRole('img', { name: /^(커맨드|컨트롤) \+ 엔터$/ })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(tooltip).toBeHidden();
  await expect(input(page)).toHaveText('Shortcut guidance');
});
