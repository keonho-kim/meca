// Purpose: Exercise first-login, folder creation, attachment menus and real local model discovery.
// Pattern: Browser-to-engine usability regression contracts.
// Usage: Run through the Playwright browser suite.
// Related: cmd/meca/ui_browser_test.go, webui/src/pages/workspace/ui/navigation/folder-picker.tsx.

import { readFile } from 'node:fs/promises';
import { expect, type Page } from '@playwright/test';
import { type BrowserFixture, connectBrowser, createInGroup, skillTest, test } from '#e2e/fixture';

async function login(page: Page, fixture: BrowserFixture, entireLine = false) {
  await page.goto(`${fixture.url}/ui/`);
  const token = (await readFile(fixture.tokenFile, 'utf8')).trim();
  await page
    .getByRole('textbox', { name: /^서버 토큰/ })
    .fill(entireLine ? `Server token: ${token}` : token);
  await page.getByRole('button', { name: '연결', exact: true }).click();
  await expect(page.getByRole('navigation', { name: '워크스페이스', exact: true })).toBeVisible();
}

test('an anonymous first visit does not call protected APIs and the printed token line authenticates', {
  tag: '@smoke',
}, async ({ server: fixture, page }) => {
  const rejected: string[] = [];
  page.on('response', (response) => {
    if (response.status() === 401) rejected.push(new URL(response.url()).pathname);
  });
  await login(page, fixture, true);
  expect(rejected).toEqual([]);
  await page.reload();
  await expect(page.getByRole('navigation', { name: '워크스페이스', exact: true })).toBeVisible();
  expect(rejected).toEqual([]);
});

skillTest(
  'sidebar navigation preserves access to settings, skills and attachments',
  async ({ server: fixture, page }) => {
    await connectBrowser(page, fixture);
    await createInGroup(page);
    const collapse = page.getByRole('button', { name: '사이드바 접기', exact: true });
    const settings = page.getByRole('button', { name: '설정', exact: true });
    await collapse.press('Enter');
    await page
      .getByRole('navigation', { name: '워크스페이스', exact: true })
      .getByRole('button', { name: '사이드바 펼치기', exact: true })
      .press('Space');
    await expect(collapse).toBeVisible();
    await settings.click();
    const dialog = page.getByRole('dialog', { name: '설정', exact: true });
    for (const label of ['모델', '실행']) {
      const item = dialog.getByRole('button', { name: label, exact: true });
      await expect(item).toBeVisible();
    }
    await dialog.getByRole('button', { name: '닫기', exact: true }).click();
    const composer = page.locator('[data-testid="composer"]');
    await expect(page.getByTestId('execution-status')).toContainText('Single');
    await composer.getByRole('button', { name: '첨부, 스킬 및 모드', exact: true }).click();
    await page.getByRole('menuitem', { name: '스킬 목록 보기', exact: true }).click();
    const skills = page.getByRole('dialog', { name: '스킬', exact: true });
    await expect(skills).toBeVisible();
    await skills.getByRole('button', { name: /create-skill.*입력에 스킬 넣기/ }).click();
    await expect(skills).toBeHidden();
    await expect(page.getByRole('tab', { name: '대화', exact: true })).toHaveAttribute(
      'aria-selected',
      'true'
    );
    await expect(page.getByRole('combobox', { name: '작업 입력', exact: true })).toContainText('$');
    await expect(page.getByRole('combobox', { name: '작업 입력', exact: true })).toBeFocused();
    const choosing = page.waitForEvent('filechooser');
    await composer.getByRole('button', { name: '첨부, 스킬 및 모드', exact: true }).click();
    await page.getByRole('menuitem', { name: '이미지 첨부', exact: true }).click();
    await (await choosing).setFiles(`${fixture.home}/fixture.png`);
    await expect(page.getByRole('group', { name: /^fixture\.png/ })).toBeVisible();
  }
);

test('workspace folder creation and explicit selection open the chosen workspace', async ({
  server: fixture,
  page,
}) => {
  const name = `workspace-${crypto.randomUUID()}`;
  await connectBrowser(page, fixture);
  await page.getByRole('button', { name: '워크스페이스 추가', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '워크스페이스 추가', exact: true });
  await dialog.getByRole('textbox', { name: '경로', exact: true }).fill(fixture.home);
  await dialog.getByRole('textbox', { name: '경로', exact: true }).press('Enter');
  await dialog.getByRole('button', { name: '새 폴더', exact: true }).click();
  await dialog.getByRole('textbox', { name: '폴더 이름', exact: true }).fill(name);
  await dialog.getByRole('button', { name: '만들기', exact: true }).click();
  await expect(dialog.getByRole('textbox', { name: '폴더 이름', exact: true })).toBeHidden();
  await dialog.getByRole('button', { name: '폴더 선택', exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(
    page.locator('[data-testid="workspace-name"]').filter({ hasText: name })
  ).toBeVisible();
  await page.getByRole('button', { name: '워크스페이스 추가', exact: true }).click();
  await dialog.getByRole('textbox', { name: '경로', exact: true }).fill(fixture.home);
  await dialog.getByRole('textbox', { name: '경로', exact: true }).press('Enter');
  await dialog.getByRole('button', { name: 'beta', exact: true }).dblclick();
  await expect(dialog).toBeHidden();
});

test('global model candidates follow the server address before a conversation is selected', async ({
  server: fixture,
  page,
}) => {
  await connectBrowser(page, fixture);
  await page.route('**/v1/command', async (route) => {
    const command = route.request().postDataJSON();
    if (!command?.discoverModels) return route.continue();
    const id = command.discoverModels.endpoint.endsWith(':10001')
      ? 'catalog-first'
      : 'catalog-second';
    await route.fulfill({ json: { models: { items: [{ id }] } } });
  });
  await page.getByRole('button', { name: '설정', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  const address = dialog.getByRole('textbox', { name: /^Base URL/ });
  const model = dialog.getByRole('combobox', { name: /^모델 ID/ });
  await expect(address).toBeVisible();
  await address.fill('http://127.0.0.1:10001');
  await model.click();
  await expect(page.getByRole('option', { name: 'catalog-first', exact: true })).toBeVisible();
  await address.fill('http://127.0.0.1:10002');
  await model.click();
  await expect(page.getByRole('option', { name: 'catalog-second', exact: true })).toBeVisible();
  await expect(page.getByRole('option', { name: 'catalog-first', exact: true })).toBeHidden();
});
