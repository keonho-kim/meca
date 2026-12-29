// Purpose: Verify keyboard command and skill selection.
// Pattern: Portable interaction checks against isolated workspaces.
// Usage: Playwright runs these in Chromium, Firefox and WebKit.
// Related: webui/src/pages/workspace/ui/composer/composer-palette.tsx.
import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { connectBrowser, create, input, test } from '#e2e/fixture';

test.use({ bundledSkills: true });

test('command palette filters commands and inserts skills without submitting the draft', async ({
  page,
  server,
}) => {
  await connectBrowser(page, server);
  await create(page);
  const draft = input(page);
  await draft.fill('Keep this draft ');
  await draft.press('Control+k');
  const palette = page.getByRole('dialog', { name: '명령 및 스킬' });
  const query = palette.getByRole('combobox');
  await expect(query).toBeFocused();
  const skill = palette.getByRole('option').filter({ hasText: '$architecture' });
  await query.fill('$arc');
  await expect(skill).toBeVisible();
  await query.fill('!dir');
  await expect(skill).toBeHidden();
  await expect(palette.getByRole('option').filter({ hasText: '!dir' })).toBeVisible();
  await query.press('ArrowDown');
  await query.press('Enter');
  await expect(page.getByRole('tab', { name: '파일', exact: true })).toHaveAttribute(
    'aria-selected',
    'true'
  );
  await expect(draft).toContainText('Keep this draft');
  await page.getByRole('button', { name: '첨부, 스킬 및 모드', exact: true }).click();
  await page.getByRole('menuitem', { name: '명령 및 스킬' }).click();
  await query.fill('$arc');
  await skill.click();
  await expect(draft).toBeFocused();
  await expect(draft).toContainText('Keep this draft');
  await expect(draft).toContainText('architecture');
  await draft.press('Meta+k');
  await expect(query).toBeFocused();
  await query.press('Escape');
  await expect(draft).toBeFocused();
  await expect(draft).toContainText('architecture');
});

test('inline commands and skill mentions keep keyboard focus and surrounding text', async ({
  page,
  server,
}) => {
  await connectBrowser(page, server);
  await create(page);
  const draft = input(page);
  await draft.fill('!');
  const commands = page.getByRole('listbox', { name: '명령' });
  await expect(commands.getByRole('option').filter({ hasText: '!dir' })).toBeVisible();
  await expect(draft).toBeFocused();
  await draft.press('Escape');
  await expect(commands).toBeHidden();
  await draft.fill('Use $arc');
  const skills = page.getByRole('listbox', { name: '스킬' });
  await expect(skills.getByRole('option').filter({ hasText: '$architecture' })).toBeVisible();
  await draft.press('Tab');
  await expect(draft).toContainText('architecture');
  await expect(draft).toContainText('Use ');
  await expect(draft).toBeFocused();
});

test('inline project mentions and quick mode choice preserve unsent work', async ({
  page,
  server,
}) => {
  await connectBrowser(page, server);
  await create(page);
  const draft = input(page);
  await mkdir(join(server.projectA, 'guide notes'));
  await draft.fill('Look @guide');
  await expect(page.getByRole('option').filter({ hasText: 'guide notes/' })).toBeVisible();
  await draft.press('Enter');
  await expect(draft).toContainText('Look [guide notes/](guide%20notes/)');
  await draft.fill('Check @SAM');
  await expect(page.getByRole('listbox')).toContainText('일치하는 후보가 없습니다');
  await draft.fill('Check @sam');
  await expect(page.getByRole('option').filter({ hasText: 'sample.go' })).toBeVisible();
  await draft.press('Enter');
  await expect(draft).toContainText('Check [sample.go](sample.go)');
  const menu = page.getByRole('button', { name: '첨부, 스킬 및 모드', exact: true });
  await menu.focus();
  await menu.press('ArrowDown');
  await page.getByRole('menuitem', { name: 'Swarm' }).click();
  await expect(page.getByTestId('execution-status')).toContainText('Swarm');
  await expect(draft).toContainText('Check [sample.go](sample.go)');
  await menu.click();
  await expect(page.getByRole('menuitem', { name: 'Swarm' })).toHaveAttribute(
    'aria-current',
    'true'
  );
  await page.keyboard.press('Escape');
  await expect(menu).toBeFocused();
});

test('file drop offers a project mention without importing file content', async ({
  page,
  server,
}) => {
  await connectBrowser(page, server);
  await create(page);
  const draft = input(page);
  await draft.fill('Review');
  await draft.press('End');
  await draft.evaluate((element) => {
    const dataTransfer = new DataTransfer();
    dataTransfer.items.add(new File(['outside data'], 'sample.go', { type: 'text/plain' }));
    element.dispatchEvent(new DragEvent('drop', { bubbles: true, cancelable: true, dataTransfer }));
  });
  await expect(page.getByRole('option').filter({ hasText: 'sample.go' })).toBeVisible({
    timeout: 4000,
  });
  await draft.press('Enter');
  await expect(draft).toContainText('Review [sample.go](sample.go)');
  await expect(draft).not.toContainText('outside data');
});
