// Purpose: Verify independent workspace execution, queued follow-ups and durable conversation history.
// Pattern: Browser-to-engine contracts with an isolated provider and owned hold cleanup.
// Usage: Run through the Playwright browser suite.
// Related: webui/e2e/fixture.ts, cmd/meca/ui_browser_test.go.
import { expect } from '@playwright/test';
import { connectBrowser, create, input, required, rpc, send, test } from '#e2e/fixture';

const archiveTest = test.extend({ archive: true });

test.beforeEach(async ({ page, server: fixture }) => {
  await connectBrowser(page, fixture);
});
test('multiple projects continue independently and one completed predecessor runs a follow-up once', {
  tag: '@smoke',
}, async ({ server: fixture, page }) => {
  const first = await create(page);
  await send(page, 'HOLD_FIXTURE alpha first');
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeVisible();
  await expect(page.locator('[data-testid="live-output"]')).toContainText('Fixture');
  await input(page).fill('Captured follow-up once');
  for (const modifier of ['ctrlKey', 'metaKey']) {
    const allowed = await input(page).evaluate(
      (node, key) =>
        node.dispatchEvent(
          new KeyboardEvent('keydown', { key: 'Tab', [key]: true, bubbles: true, cancelable: true })
        ),
      modifier
    );
    expect(allowed).toBe(true);
  }
  await input(page).press('Control+Enter');
  await expect(page.getByRole('region', { name: '대기 중인 요청' })).toBeVisible();
  await create(page);
  await send(page, 'HOLD_FIXTURE alpha second');
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeVisible();
  await expect(page.locator('[data-testid="live-output"]')).toContainText('Fixture');
  await create(page, 'beta');
  await send(page, 'HOLD_FIXTURE beta first');
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeVisible();
  expect(
    (await rpc(page, { listWorkspaces: {} })).workspaces?.items?.reduce(
      (n, w) => n + (w.activeTasks ?? 0),
      0
    )
  ).toBe(3);
  // Both local generations are occupied. The queued third request must still be cancellable.
  await page.getByRole('button', { name: '작업 중지', exact: true }).click();
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeHidden();
  await page.request.post(`${fixture.provider}/test/release`);
  await page
    .locator('[data-testid="session-row"]')
    .filter({ hasText: 'HOLD_FIXTURE alpha first' })
    .getByRole('link')
    .click();
  const parts = new URL(first).pathname.split('/');
  await expect
    .poll(
      async () =>
        (await rpc(page, { listTasks: { sessionId: parts[5] } }, parts[3])).tasks?.items?.length
    )
    .toBe(2);
  await expect(page.locator('[data-testid="history-rows"]')).toContainText(
    'Captured follow-up once'
  );
  expect(
    (await rpc(page, { listTasks: { sessionId: parts[5] } }, parts[3])).tasks?.items?.length
  ).toBe(2);
  await expect(page.getByRole('region', { name: '대기 중인 요청' })).toBeHidden();
});

archiveTest(
  'paging through long history allows returning to the latest saved response',
  async ({ server: fixture, page }) => {
    const workspaces = required((await rpc(page, { listWorkspaces: {} })).workspaces);
    await page.goto(
      `${fixture.url}/ui/w/${workspaces.defaultId}/c/${required(fixture.archiveSession)}`
    );
    await expect(page.locator('[data-testid="history-rows"]')).toContainText('Archive message 299');
    for (let index = 0; index < 4; index++) {
      const response = page.waitForResponse(
        (response) =>
          response.url().endsWith('/v1/command') && !!response.request().postDataJSON()?.history
      );
      await page
        .getByRole('tabpanel', { name: '대화', exact: true })
        .getByRole('button', { name: '이전 기록 더 보기', exact: true })
        .click();
      await response;
    }
    await page.getByRole('button', { name: '최신 메시지로 이동', exact: true }).click();
    await expect(page.locator('[data-testid="history-rows"]')).toContainText('Archive message 299');
  }
);

test('deleting an idle conversation removes its saved content and browser navigation cannot restore it', async ({
  page,
}) => {
  await create(page);
  await send(page, 'Delete this fixture conversation');
  await expect(page.locator('[data-testid="history-rows"]')).toContainText(
    'Completed: Delete this fixture conversation'
  );
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeHidden();
  await page
    .getByTestId('session-row')
    .filter({ has: page.locator('[aria-current="page"]') })
    .getByRole('button', { name: '대화 삭제', exact: true })
    .click();
  const result = page.waitForResponse(
    (response) =>
      response.url().endsWith('/v1/command') && !!response.request().postDataJSON()?.deleteSession
  );
  await page
    .getByRole('dialog', { name: '대화 삭제', exact: true })
    .getByRole('button', { name: '대화 삭제', exact: true })
    .click();
  expect((await result).status()).toBe(200);
  await expect(page).not.toHaveURL(/\/c\/session_/);
  await page.goBack();
  await expect(
    page
      .locator('[data-testid="history-rows"]')
      .filter({ hasText: 'Delete this fixture conversation' })
  ).toHaveCount(0);
});
