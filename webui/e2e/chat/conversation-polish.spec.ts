// Purpose: Verify sent references and recovery from rejected model settings.
// Pattern: Browser-to-engine presentation regression contracts.
// Usage: Run through the Playwright browser suite.
// Related: cmd/meca/ui_provider_test.go, webui/src/pages/workspace/ui/chat/chat.tsx.

import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { connectBrowser, createInGroup, input, openSettings, skillTest, test } from '#e2e/fixture';

test.beforeEach(async ({ page, server: fixture }) => {
  await mkdir(join(fixture.projectA, 'polish-folder'), { recursive: true });
  await connectBrowser(page, fixture);
  await createInGroup(page);
  await expect(page.locator('[data-testid="execution-status"]')).toContainText('입력');
});
skillTest(
  'references stay in their work area and sent messages retain their references',
  async ({ page }) => {
    await page.getByRole('tab', { name: '파일', exact: true }).click();
    for (const name of ['README.md', 'polish-folder']) {
      await page.getByRole('button', { name: `파일 작업 · ${name}`, exact: true }).click();
      await page.getByRole('menuitem', { name: '추가하기', exact: true }).click();
      await expect(page.getByRole('tab', { name: '파일', exact: true })).toHaveAttribute(
        'aria-selected',
        'true'
      );
    }
    await page.getByRole('tab', { name: '스킬', exact: true }).click();
    await page
      .locator('[data-testid="skill-entry"]')
      .filter({ hasText: 'architecture' })
      .getByRole('button', { name: /입력창에 스킬 삽입/ })
      .click();
    await expect(page.getByRole('tab', { name: '스킬', exact: true })).toHaveAttribute(
      'aria-selected',
      'true'
    );
    await expect(input(page)).toContainText('architecture');
    await input(page).pressSequentially(' Inspect these references');
    await page
      .locator('[data-testid="composer"]')
      .getByRole('button', { name: '전송', exact: true })
      .click();
    await expect(page.getByRole('tab', { name: '대화', exact: true })).toHaveAttribute(
      'aria-selected',
      'true'
    );
    const message = page.locator('[data-testid="history-row"][data-message-role="user"]').last();
    await expect(message).toContainText('Inspect these references');
    await expect(message).not.toContainText('Selected path references');
    for (const reference of ['README.md', 'polish-folder', 'architecture']) {
      await expect(message).toContainText(reference);
    }
    await expect(page.locator('[data-testid="execution-status"]')).not.toContainText('대기 중');
  }
);

test('model save keeps the confirmation open on rejection and closes after a successful retry', async ({
  server: fixture,
  page,
}) => {
  await openSettings(page);
  const modal = page.getByRole('dialog');
  await modal.getByRole('textbox', { name: /^기본 URL/ }).fill(`${fixture.provider}/v1`);
  await modal.getByRole('combobox', { name: /^모델 ID/ }).click();
  await page.getByRole('option', { name: 'fixture-model', exact: true }).click();
  let reject = true;
  await page.route('**/v1/command', async (route) => {
    if (reject && route.request().postDataJSON()?.setModel) {
      reject = false;
      await route.fulfill({
        json: { error: { code: 'unavailable', message: 'Model settings fixture rejection' } },
      });
    } else await route.continue();
  });
  await modal.getByRole('button', { name: '저장', exact: true }).click();
  const confirm = page.getByRole('alertdialog');
  await confirm.getByRole('button', { name: '아니오', exact: true }).click();
  await expect(modal).toBeVisible();
  await modal.getByRole('button', { name: '저장', exact: true }).click();
  await confirm.getByRole('button', { name: '네', exact: true }).click();
  await expect(confirm).toContainText('Model settings fixture rejection');
  await expect(modal).toBeVisible();
  await confirm.getByRole('button', { name: '네', exact: true }).click();
  await expect(modal).toHaveCount(0);
  await expect(confirm).toHaveCount(0);
});
