// Purpose: Check that picking a mode before the first message keeps the mobile draft.
// Pattern: UI flow through the narrow navigation drawer and attached menu.
// Usage: Playwright composer checks.
// Related: webui/src/pages/workspace/model/composer/use-composer-session.ts.
import { expect } from '@playwright/test';
import { connectBrowser, input, test } from '#e2e/fixture';

test('mode selection on a new workspace keeps the mobile draft', async ({ page, server }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 375, height: 740 });
  await connectBrowser(page, server);
  await page.getByRole('button', { name: '열기', exact: true }).click();
  await page
    .getByRole('dialog', { name: '탐색' })
    .getByRole('button', { name: 'alpha', exact: true })
    .click();
  await expect(page.getByRole('dialog', { name: '탐색' })).toBeHidden();
  const draft = input(page);
  await draft.fill('초안 유지');
  await expect(draft).toContainText('초안 유지');
  const menu = page.getByRole('button', { name: '첨부, 스킬 및 모드', exact: true });
  await menu.click();
  await expect(draft).toContainText('초안 유지');
  const team = page.getByRole('menuitem', { name: 'Team', exact: true });
  await team.click();
  await expect(page.getByTestId('execution-status')).toContainText('Team');
  await expect(page.getByRole('heading', { name: '어떤 작업을 시작할까요?' })).toBeVisible();
  await expect(draft).toContainText('초안 유지');
});
