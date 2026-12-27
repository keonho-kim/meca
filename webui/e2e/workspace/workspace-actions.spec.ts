// Purpose: Verify guarded file writes, skill mentions, global model setup and image delivery.
// Pattern: Browser-to-Go behavior contracts with isolated model fixtures.
// Usage: Run through the Playwright browser suite.
// Related: webui/e2e/fixture.ts, cmd/meca/ui_browser_test.go.

import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { connectBrowser, create, input, readReply, rpc, send, skillTest, test } from '#e2e/fixture';

test.beforeEach(async ({ page, server: fixture }) => {
  await connectBrowser(page, fixture);
});
skillTest(
  'files use complete revision-bound saves and skills insert canonical mentions',
  async ({ server: fixture, page }) => {
    await writeFile(
      join(fixture.projectA, 'sample.go'),
      'package sample\n\nfunc Value() int { return 1 }\n'
    );
    await create(page);
    await send(page, '!dir');
    await page.getByRole('button', { name: '파일 작업 · sample.go', exact: true }).click();
    await page.getByRole('menuitem', { name: '추가하기', exact: true }).click();
    await page.getByRole('button', { name: 'sample.go', exact: true }).click();
    await page
      .getByRole('textbox', { name: /sample\.go$/ })
      .fill('package sample\n\nfunc Value() int { return 42 }\n');
    await page.getByRole('button', { name: '저장', exact: true }).click();
    await expect(page.getByRole('button', { name: '저장', exact: true })).toBeDisabled();
    await expect(page.getByText('저장했습니다', { exact: true }).first()).toBeVisible();
    await expect
      .poll(() => readFile(join(fixture.projectA, 'sample.go'), 'utf8'))
      .toContain('return 42');
    await page
      .getByRole('textbox', { name: /sample\.go$/ })
      .fill('package sample\n\nfunc Value() int { return 43 }\n');
    await writeFile(
      join(fixture.projectA, 'sample.go'),
      'package sample\n\nfunc Value() int { return 99 }\n'
    );
    await page.getByRole('button', { name: '저장', exact: true }).click();
    await expect(page.getByText('file changed', { exact: false })).toBeVisible();
    await expect(page.getByRole('textbox', { name: /sample\.go$/ })).toContainText('return 43');
    await page
      .locator('[data-testid="document-toolbar"]')
      .getByRole('button', { name: '취소', exact: true })
      .click();
    await page.getByRole('button', { name: '변경 버리기', exact: true }).click();
    await page
      .locator('[data-testid="workspace-header"]')
      .getByRole('tab', { name: '스킬', exact: true })
      .click();
    await page.locator('[data-testid="skill-entry"]').filter({ hasText: 'architecture' }).click();
    await expect(page.locator('[data-testid="skill-document"]')).toContainText('architecture');
    await page
      .locator('[data-testid="skill-entry"]')
      .filter({ hasText: 'architecture' })
      .getByRole('button', { name: /입력에 스킬 넣기/ })
      .click();
    await expect(input(page)).toHaveText(/\$meca:architecture/);
    await send(page, '!model');
    const modal = page.getByRole('dialog');
    await expect(modal.getByRole('combobox', { name: 'Provider', exact: true })).toContainText(
      'vLLM'
    );
    await modal.getByRole('button', { name: '닫기', exact: true }).click();
    await page.setViewportSize({ width: 390, height: 844 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true
    );
  }
);

test('registered workspaces display authenticated images', async ({ server: fixture, page }) => {
  const added = join(fixture.home, 'gamma');
  await mkdir(added, { recursive: true });
  await page.getByRole('button', { name: '워크스페이스 추가', exact: true }).click();
  let modal = page.getByRole('dialog', { name: '워크스페이스 추가', exact: true });
  await modal.getByRole('textbox', { name: '경로', exact: true }).fill(added);
  await modal.getByRole('textbox', { name: '경로', exact: true }).press('Enter');
  await expect(modal.getByText(/\/gamma$/).first()).toBeVisible();
  await modal.getByRole('button', { name: '폴더 선택', exact: true }).click();
  await expect(
    page.locator('[data-testid="workspace-name"]').filter({ hasText: 'gamma' })
  ).toBeVisible();
  await create(page);
  const choosing = page.waitForEvent('filechooser');
  await page.getByRole('button', { name: '첨부, 스킬 및 모드', exact: true }).click();
  await page.getByRole('menuitem', { name: '이미지 첨부', exact: true }).click();
  await (await choosing).setFiles(join(fixture.home, 'fixture.png'));
  await send(page, 'Inspect the attached fixture');
  const image = page.getByRole('group', { name: '이미지 첨부', exact: true }).first();
  await expect(image).toBeVisible();
  await image.getByRole('button').click();
  modal = page.getByRole('dialog');
  await expect
    .poll(() => modal.locator('img').evaluate((image: HTMLImageElement) => image.naturalWidth))
    .toBe(16);
  await modal.getByRole('button', { name: '닫기', exact: true }).click();
});

test('mobile settings discover, diagnose and save the global model before opening a conversation', async ({
  server: fixture,
  page,
}) => {
  await expect(page).toHaveURL(/\/w\/[^/]+$/);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole('button', { name: '열기', exact: true }).click();
  await page.getByRole('button', { name: '설정', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  await expect(dialog.getByRole('combobox', { name: '설정 항목', exact: true })).toBeVisible();
  await dialog.getByRole('textbox', { name: /^Base URL/ }).fill(`${fixture.provider}/`);
  const catalog = page.waitForResponse(
    (response) =>
      response.url().endsWith('/v1/command') && !!response.request().postDataJSON()?.discoverModels
  );
  await dialog.getByRole('combobox', { name: /^모델 ID/ }).click();
  expect((await readReply(await catalog)).error).toBeUndefined();
  await page.getByRole('option', { name: 'fixture-model', exact: true }).click();
  for (const [label, key] of [
    ['연결 진단', 'diagnoseModel'],
    ['저장', 'setModel'],
  ] as const) {
    const reply = page.waitForResponse(
      (response) =>
        response.url().endsWith('/v1/command') &&
        response.request().postDataJSON()?.[key] !== undefined
    );
    await dialog.getByRole('button', { name: label, exact: true }).click();
    if (key === 'setModel')
      await page.getByRole('alertdialog').getByRole('button', { name: '네', exact: true }).click();
    const response = await reply;
    expect(response.request().postDataJSON()[key].sessionId).toBeUndefined();
    expect((await readReply(response)).error).toBeUndefined();
  }
  expect((await rpc(page, { state: { defaultModel: true } })).state?.model?.model).toBe(
    'fixture-model'
  );
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});
