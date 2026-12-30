// Purpose: Keep local native selection, cancellation and unavailable-desktop fallback distinct.
// Pattern: Real workspace registration with a controlled desktop HTTP response.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/pages/workspace/model/navigation/workspace-picker.ts, internal/serverapi/ui_folder_test.go.
import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { connectBrowser, test } from '#e2e/fixture';

test.beforeEach(async ({ page, server: fixture }) => {
  await connectBrowser(page, fixture);
  await page.unroute('**/v1/ui/pick-folder');
});

test('local native cancellation leaves the current workspace unchanged and selection registers its canonical identity', async ({
  server: fixture,
  page,
}) => {
  let path = '';
  await page.route('**/v1/ui/pick-folder', (route) => route.fulfill({ json: { path } }));
  const before = page.url();
  const add = page.getByRole('button', { name: '작업 공간 추가', exact: true });
  const canceled = page.waitForResponse((response) =>
    response.url().endsWith('/v1/ui/pick-folder')
  );
  await add.click();
  await canceled;
  await expect(add).toBeEnabled();
  await expect(page).toHaveURL(before);
  await expect(page.getByRole('dialog')).toHaveCount(0);
  path = join(fixture.home, 'native-selected');
  await mkdir(path, { recursive: true });
  await add.click();
  await expect(
    page.locator('[data-testid="workspace-name"]').filter({ hasText: 'native-selected' })
  ).toBeVisible();
  await expect(page).not.toHaveURL(before);
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('native failure, timeout and busy states keep a usable folder fallback and a safe diagnosis', async ({
  page,
}) => {
  let status = 500;
  await page.route('**/v1/ui/pick-folder', (route) =>
    route.fulfill({ status, body: 'private OS diagnostic' })
  );
  for (const [code, message] of [
    [500, '폴더 선택 창을 열 수 없습니다.'],
    [504, '폴더를 선택할 시간이 지났습니다.'],
    [409, '이미 열린 폴더 선택 창이나 작업 공간 목록에서 폴더를 선택하세요.'],
  ] as const) {
    status = code;
    await page.getByRole('button', { name: '작업 공간 추가', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: '작업 공간 추가', exact: true });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole('button', { name: '폴더 선택', exact: true })).toBeVisible();
    await dialog.getByRole('button', { name: '닫기', exact: true }).last().click();
    await expect(page.getByText(message, { exact: false })).toBeVisible();
    await expect(page.getByText('private OS diagnostic', { exact: false })).toHaveCount(0);
  }
});
