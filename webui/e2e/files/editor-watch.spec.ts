// Purpose: Revalidate the open editor without confusing sibling writes or acknowledged saves with conflicts.
// Pattern: Real browser and isolated filesystem observer regression.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/pages/workspace/model/files/file-events.ts, webui/src/pages/workspace/model/files/file-document.ts.

import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { connectBrowser, createInGroup, test } from '#e2e/fixture';

test('one watcher follows documents without full reads or false conflict banners', async ({
  server: fixture,
  page,
}) => {
  let watchers = 0;
  page.on('websocket', (socket) => {
    if (!socket.url().endsWith('/v1/ui/events')) return;
    socket.on('framesent', ({ payload }) => {
      const frame: unknown = JSON.parse(String(payload));
      if (
        frame &&
        typeof frame === 'object' &&
        'url' in frame &&
        typeof frame.url === 'string' &&
        frame.url.startsWith('/v1/files/events?')
      )
        watchers++;
    });
  });
  const name = 'watch-document.txt';
  await writeFile(join(fixture.projectA, name), 'original');
  await connectBrowser(page, fixture);
  await createInGroup(page);
  let reads = 0;
  page.on('request', (request) => {
    if (request.url().endsWith('/v1/command') && request.postDataJSON()?.editorRead) reads++;
  });
  await page.getByRole('tab', { name: '파일', exact: true }).click();
  await page.getByRole('button', { name, exact: true }).click();
  const editor = page.getByRole('textbox', { name: /watch-document\.txt$/ });
  await expect(editor).toHaveValue('original');
  await expect.poll(() => watchers).toBe(1);
  const baselineWatchers = watchers,
    baselineReads = reads;
  // Observe the resulting directory refresh instead of sleeping for fsnotify.
  const siblingRefresh = page.waitForResponse(
    (response) =>
      response.url().endsWith('/v1/command') && !!response.request().postDataJSON()?.directory
  );
  await writeFile(join(fixture.projectA, 'watch-sibling.txt'), 'sibling');
  await siblingRefresh;
  await expect(
    page.getByText('파일이 외부에서 변경되었습니다. 새로고침으로 현재 내용을 확인하세요.', {
      exact: true,
    })
  ).toHaveCount(0);
  await editor.fill('saved');
  const saved = page.waitForResponse(
    (response) =>
      response.url().endsWith('/v1/command') && !!response.request().postDataJSON()?.editorSave
  );
  await page.getByRole('button', { name: '저장', exact: true }).click();
  await saved;
  await expect(page.getByRole('button', { name: '저장', exact: true })).toBeDisabled();
  const probed = page.waitForResponse(
    (response) =>
      response.url().endsWith('/v1/command') && !!response.request().postDataJSON()?.editorProbe
  );
  await writeFile(join(fixture.projectA, name), 'external replacement');
  await probed;
  await expect(
    page.getByText('파일이 외부에서 변경되었습니다. 새로고침으로 현재 내용을 확인하세요.', {
      exact: true,
    })
  ).toBeVisible();
  expect(watchers).toBe(baselineWatchers);
  expect(reads).toBe(baselineReads);
  await expect(editor).toHaveValue('saved');
});
