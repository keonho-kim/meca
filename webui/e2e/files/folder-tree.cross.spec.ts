// Purpose: Verify a folder jump and parent navigation across a responsive layout change.
// Pattern: Portable browser test using a real directory and observed reads.
// Usage: Run the files browser suite.
// Related: webui/src/pages/workspace/ui/files/folder-dialog.tsx, webui/src/pages/workspace/api/directory.ts.
import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { connectBrowser, test } from '#e2e/fixture';

test('folder tree opens one branch and navigates without a file mutation', async ({
  page,
  server,
}) => {
  await mkdir(join(server.projectA, '00-breadcrumb/one/two'), { recursive: true });
  const { promise: registered, resolve: release } = Promise.withResolvers<void>();
  const reads: { workspace?: string; path?: string; tree: boolean }[] = [];
  let opening = false;
  await page.route('**/v1/command', async (route) => {
    const command = route.request().postDataJSON();
    if (command.listWorkspaces) await registered;
    if (command.directory && command.directory.query === undefined)
      reads.push({ workspace: command.workspaceId, path: command.directory.path, tree: opening });
    await route.continue();
  });
  try {
    await connectBrowser(page, server);
    await page.getByRole('tab', { name: '파일', exact: true }).click();
  } finally {
    release();
  }
  await expect(page.getByRole('button', { name: '00-breadcrumb', exact: true })).toBeVisible();
  opening = true;
  await page.getByRole('button', { name: '폴더 트리', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '폴더 트리' });
  const tree = dialog.getByRole('tree');
  const branch = tree.getByRole('treeitem', { name: '00-breadcrumb', exact: true });
  await expect(branch).toBeVisible();
  expect(reads).toEqual([{ workspace: expect.stringMatching(/./), path: '.', tree: false }]);
  await branch.click();
  const child = tree.getByRole('treeitem', { name: 'one', exact: true });
  await expect(child).toBeVisible();
  await expect(tree.getByRole('treeitem', { name: 'two', exact: true })).toHaveCount(0);
  await page.setViewportSize({ width: 390, height: 740 });
  await expect(child).toBeVisible();
  await child.focus();
  await child.press('Enter');
  await expect(tree.getByRole('treeitem', { name: 'two', exact: true })).toBeVisible();
  await dialog.getByRole('button', { name: '폴더 선택', exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'two', exact: true })).toBeVisible();
  await page.getByRole('button', { name: '상위 폴더', exact: true }).click();
  await expect(page.getByRole('button', { name: 'one', exact: true })).toBeVisible();
});
