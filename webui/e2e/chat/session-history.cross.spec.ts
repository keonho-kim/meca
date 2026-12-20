// Purpose: Verify conversation paging, usage and following streamed reasoning.
// Pattern: Browser interactions with an isolated conversation history.
// Usage: Run through the Playwright browser suite.
// Related: cmd/meca/ui_browser_test.go, webui/src/pages/workspace/ui/navigation/session-list.tsx.

import { expect, type Response } from '@playwright/test';
import {
  connectBrowser,
  create,
  readReply,
  required,
  rpc,
  test,
  workspaceButton,
} from '#e2e/fixture';

const archiveTest = test.extend({ archive: true });

test.beforeEach(async ({ page, server: fixture }) => {
  await connectBrowser(page, fixture);
  await workspaceButton(page, 'alpha').waitFor();
});
const operation = (response: Response, key: string) =>
  response.url().endsWith('/v1/command') && !!response.request().postDataJSON()?.[key];

test('conversation paging keeps focus and reopened conversations retain their default model', async ({
  page,
}) => {
  await create(page);
  const cold = page.url();
  await page.evaluate(async () => {
    const invoke = async (operation: object) => {
      const response = await fetch('/v1/command', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Meca-UI': '1' },
        body: JSON.stringify(operation),
      });
      const reply = await response.json();
      if (reply.error) throw Error(reply.error.code);
      return reply;
    };
    const workspaceId = (await invoke({ listWorkspaces: {} })).workspaces.items.find(
      (value: { name: string }) => value.name === 'alpha'
    ).id;
    for (let index = 0; index < 90; index++)
      await invoke({ workspaceId, selectSession: { create: true } });
  });
  const group = page
    .locator('[data-testid="workspace-group"]')
    .filter({ has: page.locator('[data-testid="workspace-name"]', { hasText: 'alpha' }) });
  await group.getByRole('button', { name: '이전 이력 더 보기', exact: true }).waitFor();
  const next = page.waitForResponse(
    (response) =>
      operation(response, 'listSessions') &&
      !!response.request().postDataJSON()?.listSessions.cursor
  );
  await group.getByRole('button', { name: '이전 이력 더 보기', exact: true }).click();
  expect((await readReply(await next)).error).toBeUndefined();
  const list = group.getByRole('group', { name: '대화 목록', exact: true });
  const first = list.getByRole('link').first();
  const href = await first.evaluate((node) => {
    if (!(node instanceof HTMLAnchorElement)) throw new Error('Expected a conversation link');
    node.focus();
    return node.getAttribute('href');
  });
  expect(href).toBeTruthy();
  const added = await rpc(
    page,
    { selectSession: { create: true } },
    new URL(cold).pathname.split('/')[3]
  );
  expect(added.state?.session?.id).toBeTruthy();
  await expect(list.locator(`a[href$="/${added.state?.session?.id}"]`)).toBeAttached();
  await list.evaluate((node) => {
    node.scrollTop = node.scrollHeight;
  });
  await expect.poll(() => list.evaluate((node) => node.scrollTop)).toBeGreaterThan(0);
  const retained = list.locator(`a[href=${JSON.stringify(href)}]`);
  await expect(retained).toBeFocused();
  await list.evaluate((node) => {
    node.scrollTop = 0;
  });
  await expect(retained).toBeInViewport();
  await page.goto(cold);
  await page.getByLabel('작업 입력', { exact: true }).fill('Reopened after runtime eviction');
  await page.getByRole('button', { name: /^(전송|보내기)$/, exact: true }).click();
  await expect(page.locator('[data-testid="history-rows"]')).toContainText(
    'Completed: Reopened after runtime eviction'
  );
});

test('the composer status line displays completed usage', async ({ page }) => {
  await create(page);
  await expect(page.locator('[data-testid="execution-status"]')).toBeVisible();
  await expect(page.locator('[data-testid="execution-status"]')).toContainText(/입력 0.*출력 0/);
  await page.getByLabel('작업 입력', { exact: true }).fill('METRICS_FIXTURE');
  await page.getByRole('button', { name: /^(전송|보내기)$/, exact: true }).click();
  await expect(page.locator('[data-testid="completion-summary"]')).toContainText(
    /소요 시간 \d{2}:\d{2}:\d{2}.*입력 13.*출력 7/
  );
  const status = page.getByTestId('execution-status');
  await expect(status).toContainText(/입력 13.*출력 7.*tok\/s/);
  await page.reload();
  await expect(status).toContainText(/입력 13.*출력 7.*tok\/s/);
});

archiveTest(
  'long Thinking follows the newest output and respects an upward scroll',
  async ({ page, server: fixture }) => {
    await create(page);
    const active = new URL(page.url());
    const archive = active.pathname.replace(/session_[^/]+$/, required(fixture.archiveSession));
    await page.goto(new URL(archive, active).href);
    await expect(page.locator('[data-testid="history-rows"]')).toContainText('Archive message 299');
    const body = page.locator('[data-testid="workspace-body"]');
    const jump = page.locator('.astryx-chat-layout-scroll-button');
    await page.getByLabel('작업 입력', { exact: true }).fill('LONG_THINKING_FIXTURE');
    await page.getByRole('button', { name: /^(전송|보내기)$/, exact: true }).click();
    const reasoning = page.locator('[data-testid="live-output"] [data-testid="thinking"]');
    await expect(reasoning.getByText('First reasoning tail', { exact: true })).toBeInViewport();
    await page.request.post(`${fixture.provider}/test/expand-thinking`);
    const second = reasoning.getByText('Second reasoning tail', { exact: true });
    await expect(second).toBeInViewport();
    await body.hover();
    await page.mouse.wheel(0, -600);
    await expect(jump).not.toHaveAttribute('inert');
    await page.request.post(`${fixture.provider}/test/finish-thinking`);
    const third = reasoning.getByText('Third reasoning tail', { exact: true });
    await expect(third).toBeAttached();
    await expect(third).not.toBeInViewport();
    await expect(jump).not.toHaveAttribute('inert');
    await page.getByRole('button', { name: '작업 중지', exact: true }).click();
  }
);
