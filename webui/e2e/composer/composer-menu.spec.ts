// Purpose: Verify attachment menu behavior and image paste/drop routing.
// Pattern: Browser-to-Go behavior contracts with isolated model fixtures.
// Usage: Run through the Playwright browser suite.
// Related: webui/e2e/fixture.ts, cmd/meca/ui_browser_test.go.

import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { connectBrowser, create, input, send, test } from '#e2e/fixture';

test.beforeEach(async ({ page, server: fixture }) => {
  await connectBrowser(page, fixture);
});
test('the composer opens the attachment menu and Escape closes it', async ({ page }) => {
  await create(page);
  await expect(
    page.getByRole('heading', { name: '어떤 작업을 시작할까요?', exact: true })
  ).toBeVisible();
  await expect(input(page)).toBeEnabled();
  const composer = page.locator('[data-testid="composer"]'),
    plus = composer.getByRole('button', { name: '첨부, 스킬 및 모드', exact: true });
  await expect(page.getByRole('menuitem', { name: '스킬 목록 보기', exact: true })).toBeHidden();
  await plus.click();
  await expect(plus).toHaveAttribute('aria-expanded', 'true');
  await expect(page.getByRole('menuitem', { name: '스킬 목록 보기', exact: true })).toBeVisible();
  await expect(page.locator('input[type=file]')).toHaveAttribute('accept', 'image/*');
  await page.keyboard.press('Escape');
  await expect(plus).toHaveAttribute('aria-expanded', 'false');
  await expect(page.getByRole('menuitem', { name: '스킬 목록 보기', exact: true })).toBeHidden();
  await send(page, 'Astryx composition contract');
  await expect(
    page.getByRole('heading', { name: '어떤 작업을 시작할까요?', exact: true })
  ).toBeHidden();
  await expect(page.locator('[data-testid="history-rows"]')).toContainText(
    'Astryx composition contract'
  );
});

test('composer accepts native image pastes and drops without duplicate attachments', async ({
  server: fixture,
  page,
}) => {
  await create(page);
  const bytes = (await readFile(join(fixture.home, 'fixture.png'))).toString('base64');
  const transfer = await page.evaluateHandle((bytes) => {
    const data = new DataTransfer();
    data.items.add(
      new File([Uint8Array.from(atob(bytes), (c) => c.charCodeAt(0))], 'drop.png', {
        type: 'image/png',
      })
    );
    return data;
  }, bytes);
  await page.locator('[data-testid="composer"]').dispatchEvent('drop', { dataTransfer: transfer });
  await expect(page.getByRole('group', { name: /^drop\.png/ })).toHaveCount(1);
  await input(page).dispatchEvent('drop', { dataTransfer: transfer });
  await expect(page.getByRole('group', { name: /^drop\.png/ })).toHaveCount(2);
  await transfer.dispose();
  await input(page).focus();
  await input(page).evaluate((editor, bytes) => {
    const data = new DataTransfer();
    data.items.add(
      new File([Uint8Array.from(atob(bytes), (c) => c.charCodeAt(0))], 'paste.png', {
        type: 'image/png',
      })
    );
    editor.dispatchEvent(
      new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true })
    );
  }, bytes);
  await expect(page.getByRole('group', { name: /^paste\.png/ })).toHaveCount(1);
});
