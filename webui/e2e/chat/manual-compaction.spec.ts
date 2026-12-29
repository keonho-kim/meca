// Purpose: Verify a manual compaction command submits a summary-only task for the open conversation.
// Pattern: Browser workflow test over the real native API.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/pages/workspace/model/commands.ts, webui/e2e/fixture.ts.
import { expect } from '@playwright/test';
import { connectBrowser, create, input, send, test } from '#e2e/fixture';

test('manual compaction keeps the short conversation visible after reload', async ({
  page,
  server: fixture,
}) => {
  await connectBrowser(page, fixture);
  await create(page);
  const original = 'Remember that the selected folder is blue.';
  await send(page, original);
  await expect(page.getByText(`Completed: ${original}`, { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: '중지', exact: true })).toHaveCount(0);

  const submitted = page.waitForRequest(
    (request) =>
      request.method() === 'POST' &&
      request.url().endsWith('/v1/command') &&
      request.postDataJSON()?.start?.text === '!compact'
  );
  await input(page).fill('!compact');
  await input(page).press('Escape');
  await input(page).press('Enter');
  const command = (await submitted).postDataJSON().start;
  expect(command.sessionId).toMatch(/^session_/);
  expect(command.attachmentIds ?? []).toHaveLength(0);
  expect(command.paths ?? []).toHaveLength(0);
  await expect(page.getByText('문맥 압축됨', { exact: true })).toHaveCount(1);
  await expect(input(page)).toHaveText('');

  await page.reload();
  const history = page.getByRole('log');
  await expect(history).toHaveAttribute('aria-live', 'polite');
  await expect(history.getByText(original, { exact: true })).toBeVisible();
  await expect(history.getByText('문맥 압축됨', { exact: true })).toHaveCount(1);
});

test('restored activity leaves the composer usable and clears on completion', async ({
  page,
  server,
}) => {
  await connectBrowser(page, server);
  await create(page);
  await send(page, 'SCROLL_BURST_FIXTURE');
  await expect(page.getByTestId('live-output')).toContainText('Burst ready.');
  let compacting = true;
  await page.route('**/v1/command', async (route) => {
    const request = route.request().postDataJSON();
    if (!request.state?.sessionId) return route.continue();
    const response = await route.fetch({
      headers: { ...route.request().headers(), accept: 'application/json' },
    });
    const json = await response.json();
    const state = json.state;
    if (state.task?.id) {
      state.activity = [
        {
          taskId: state.task.id,
          agent: 'peer',
          workspaceId: request.workspaceId,
          sessionId: request.state.sessionId,
          ...(compacting
            ? { kind: 'compaction_started', notice: { code: 'COMPACTION_STARTED' } }
            : { kind: 'tool_input_started' }),
        },
      ];
    }
    await route.fulfill({ response, json });
  });
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await page.setViewportSize({ width: 375, height: 680 });
  const indicator = page.locator('[data-slot="work-indicator"]');
  await page.reload();
  await expect(indicator).toContainText('문맥 압축 중');
  await expect(indicator.locator('[data-slot="phase-dots"]')).toHaveCSS('animation-name', 'none');
  await input(page).fill('keep this draft');
  await expect(input(page)).toBeFocused();
  compacting = false;
  await page.reload();
  await expect(indicator).toContainText('도구 입력 생성 중');
  await page.unroute('**/v1/command');
  await page.request.post(`${server.provider}/test/start-burst`);
  await expect(indicator).toBeEmpty();
});
