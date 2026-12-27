// Purpose: Verify full names, scaled settings and accurate unsaved-model instructions.
// Pattern: Rendered presentation regression contracts.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/pages/workspace/ui/settings/settings.tsx, cmd/meca/ui_browser_test.go.

import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { connectBrowser, createInGroup, test, workspaceButton } from '#e2e/fixture';

test.beforeEach(async ({ page, server: fixture }) => {
  await connectBrowser(page, fixture);
  await createInGroup(page);
});
test('closing a dirty model draft describes model settings rather than file changes', async ({
  page,
}) => {
  await page.getByRole('button', { name: '설정', exact: true }).click();
  const settings = page.getByRole('dialog', { name: '설정', exact: true });
  const address = settings.getByRole('textbox', { name: /^Base URL/ });
  await address.fill(`${await address.inputValue()}/draft`);
  await settings.getByRole('button', { name: '일반', exact: true }).click();
  await page.setViewportSize({ width: 320, height: 700 });
  await settings.getByRole('combobox', { name: '설정 항목' }).click();
  await page.getByRole('option', { name: '모델', exact: true }).click();
  await expect(address).toHaveValue(/\/draft$/);
  await settings.getByRole('button', { name: '닫기', exact: true }).click();
  await expect(
    page.getByText('모델 설정 변경을 저장하거나 버린 뒤 닫으세요.', { exact: true })
  ).toBeVisible();
  await page.getByRole('button', { name: '계속 편집', exact: true }).click();
  await expect(address).toHaveValue(/\/draft$/);
});
test('settings labels remain visible at double text size', async ({ page }) => {
  await page.getByRole('button', { name: '설정', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  await page.evaluate(() => {
    document.documentElement.style.fontSize = '200%';
  });
  for (const label of ['모델', '실행']) {
    const button = dialog.getByRole('button', { name: label, exact: true });
    await expect(button).toBeVisible();
    await button.click();
  }
});
test('a long project name exposes its full path through the native tooltip', async ({
  page,
  server: fixture,
}) => {
  const name = '고객_데이터_분석_프로젝트_운영_워크스페이스_장기보관';
  const path = join(fixture.home, name);
  await mkdir(path, { recursive: true });
  await page.getByRole('button', { name: '워크스페이스 추가', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '워크스페이스 추가', exact: true });
  await dialog.getByRole('textbox', { name: '경로', exact: true }).fill(path);
  await dialog.getByRole('textbox', { name: '경로', exact: true }).press('Enter');
  await expect(dialog.getByRole('textbox', { name: '경로', exact: true })).toHaveAttribute(
    'placeholder',
    new RegExp(name)
  );
  await dialog.getByRole('button', { name: '폴더 선택', exact: true }).click();
  const item = workspaceButton(page, name);
  await expect(item).toBeVisible();
  await item.hover();
  await expect(page.getByRole('tooltip')).toContainText(path);
});
