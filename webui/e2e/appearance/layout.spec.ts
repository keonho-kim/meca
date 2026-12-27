// Purpose: Verify usable controls, document modes and layout boundaries with realistic content.
// Pattern: Browser-to-engine regression contracts over the isolated UI fixture.
// Usage: Run through the Playwright browser suite.
// Related: cmd/meca/ui_browser_test.go, webui/src/pages/workspace/ui/files/file-document.tsx.

import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect, type Page } from '@playwright/test';
import { connectBrowser, createInGroup, skillTest, test } from '#e2e/fixture';

const file = 'layout-review.md';
const original =
  '# Layout review\n\n```sql\nSELECT ' +
  'customer_revenue_column, '.repeat(60) +
  'id FROM reports;\n```\n';
test.beforeEach(async ({ server: fixture }) => {
  await writeFile(join(fixture.projectA, file), original);
});
test.beforeEach(async ({ page, server: fixture }) => {
  await connectBrowser(page, fixture);
  await expect(page.getByRole('navigation', { name: '워크스페이스', exact: true })).toBeVisible();
  await createInGroup(page);
});
async function openFile(page: Page) {
  await page.getByRole('tab', { name: '파일', exact: true }).click();
  await page.getByRole('button', { name: file, exact: true }).click();
  await expect(page.getByRole('textbox', { name: /layout-review\.md$/ })).toBeVisible();
}
test('the empty composer accepts pointer typing after settings closes', async ({ page }) => {
  const input = page.getByRole('combobox', { name: '작업 입력', exact: true });
  await page.getByRole('button', { name: '설정', exact: true }).click();
  const settings = page.getByRole('dialog', { name: '설정', exact: true });
  for (const name of ['OpenAI', 'Ollama', 'OpenRouter']) {
    await expect(settings.getByRole('radio', { name, exact: true })).toBeVisible();
  }
  await settings.getByRole('button', { name: '닫기', exact: true }).click();
  await input.click();
  await input.pressSequentially('Pointer typing works');
  await expect(input).toHaveText('Pointer typing works');
  await page.setViewportSize({ width: 320, height: 568 });
  await page.getByRole('tab', { name: '사용량', exact: true }).click();
  await expect(page.getByTestId('usage-report')).toBeVisible();
  await page.getByRole('tab', { name: '대화', exact: true }).click();
  await expect(input).toHaveText('Pointer typing works');
});
test('long Markdown files can switch views on a narrow screen', async ({ page }) => {
  await openFile(page);
  const preview = page.getByRole('radio', { name: 'Preview', exact: true });
  await page.setViewportSize({ width: 320, height: 844 });
  await expect(page.getByRole('radio', { name: 'Raw', exact: true })).toBeChecked();
  await preview.click();
  await expect(preview).toBeChecked();
  await page.getByRole('radio', { name: 'Raw', exact: true }).click();
  await expect(page.getByRole('radio', { name: 'Raw', exact: true })).toBeChecked();
});
test('Markdown preview reads unsaved edits and preserves editor undo and redo', async ({
  server: fixture,
  page,
}) => {
  await openFile(page);
  const editor = page.getByRole('textbox', { name: new RegExp(file.replace('.', '\\.')) });
  await editor.fill('# Unsaved preview\n\n**Draft content**');
  await editor.pressSequentially('!');
  const text = () =>
    editor.evaluate((element) =>
      element instanceof HTMLTextAreaElement ? element.value : element.textContent
    );
  const edited = await text();
  await page.getByRole('radio', { name: 'Preview', exact: true }).click();
  await expect(
    page
      .locator('[data-testid="file-document"]')
      .getByRole('heading', { name: 'Unsaved preview', exact: true })
  ).toBeVisible();
  await expect(page.locator('[data-testid="file-document"] strong')).toHaveText('Draft content');
  expect(await readFile(join(fixture.projectA, file), 'utf8')).toBe(original);
  await page.getByRole('radio', { name: 'Raw', exact: true }).click();
  expect(await text()).toBe(edited);
  const modifier = process.platform === 'darwin' ? 'Meta' : 'Control';
  await editor.focus();
  await editor.press(`${modifier}+z`);
  await expect.poll(text).not.toBe(edited);
  await editor.press(`${modifier}+Shift+z`);
  await expect.poll(text).toBe(edited);
  await page.getByRole('button', { name: '저장', exact: true }).click();
  await expect.poll(() => readFile(join(fixture.projectA, file), 'utf8')).toBe(edited);
  await writeFile(join(fixture.projectA, file), original);
});
skillTest(
  'a narrow skill dialog shows a readable document and can return to its list',
  async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.getByRole('button', { name: '첨부, 스킬 및 모드', exact: true }).click();
    await page.getByRole('menuitem', { name: '스킬 목록 보기', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: '스킬', exact: true });
    await dialog
      .locator('[data-testid="skill-entry"]')
      .filter({ hasText: 'architecture' })
      .getByRole('button')
      .first()
      .click();
    const document = dialog.locator('[data-testid="skill-document"]');
    await expect(
      document.getByRole('heading', { name: 'Software architecture', exact: true })
    ).toBeVisible();
    await dialog.getByRole('button', { name: '스킬 목록으로', exact: true }).click();
    await expect(dialog.getByRole('textbox', { name: '스킬 검색', exact: true })).toBeVisible();
  }
);
test('long queued requests leave edit and remove actions visible to a pointer', async ({
  page,
}) => {
  const input = page.getByRole('combobox', { name: '작업 입력', exact: true });
  await input.fill('HOLD_FIXTURE layout queue');
  await page.getByRole('button', { name: /^(전송|보내기)$/, exact: true }).click();
  const stop = page.getByRole('button', { name: '작업 중지', exact: true });
  await expect(stop).toBeVisible();
  try {
    await input.fill('followup_without_breaks_'.repeat(30));
    await input.press('Control+Enter');
    await page.setViewportSize({ width: 390, height: 844 });
    const queue = page.getByRole('region', { name: '예약 요청', exact: true });
    for (const label of ['편집', '제거']) {
      const action = queue.getByRole('button', { name: label, exact: true });
      await expect(action).toBeVisible();
      await action.click({ trial: true });
    }
    await input.fill('Steer the active task');
    const steer = page.getByRole('button', { name: '방향 수정', exact: true });
    await expect(steer).toBeEnabled();
    await steer.hover();
    await expect(page.getByRole('tooltip')).toContainText(/(?:⌘|Ctrl\+)↵/);
    await expect(stop).toHaveCount(0);
    await input.fill('');
    await expect(stop).toBeVisible();
  } finally {
    if (await stop.count()) {
      await stop.click();
      await expect(stop).toBeHidden();
    }
  }
});
