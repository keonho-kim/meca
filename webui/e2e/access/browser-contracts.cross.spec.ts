// Purpose: Guard startup loading, cached-module recovery and browser resource ownership.
// Pattern: Browser regressions against the embedded isolated fixture.
// Usage: Run through the Playwright browser suite.
// Related: internal/serverapi/ui_observer.go, webui/src/shared/ui/recovery/index.tsx.
import { expect } from '@playwright/test';
import { authenticateBrowser, connectBrowser, create, historyPage, test } from '#e2e/fixture';

test('a delayed login module keeps loading feedback and then accepts authentication', async ({
  page,
  server,
}) => {
  let requested = false;
  let release!: () => void;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route('**/ui/assets/connect-page-*.js', async (route) => {
    requested = true;
    await gate;
    await route.continue();
  });
  try {
    await page.goto(`${server.url}/ui/`, { waitUntil: 'domcontentloaded' });
    await expect.poll(() => requested).toBe(true);
    await expect(
      page.getByRole('status').filter({ hasText: /서버 연결을 확인|작업 공간을 준비/ })
    ).toBeVisible();
    const token = page.getByRole('textbox', { name: /^서버 토큰/ });
    await expect(token).toHaveCount(0);
    release();
    await expect(token).toBeFocused();
    const { readFile } = await import('node:fs/promises');
    await token.fill((await readFile(server.tokenFile, 'utf8')).trim());
    await page.getByRole('button', { name: '연결', exact: true }).click();
    await expect(page.getByRole('tab', { name: '대화', exact: true })).toBeVisible();
  } finally {
    release();
    await page.unroute('**/ui/assets/connect-page-*.js');
  }
});

test('a restored session opens without downloading the login form', async ({ page, server }) => {
  const loginRequests: string[] = [];
  page.on('request', (request) => {
    if (/\/ui\/assets\/connect-page-[^/]+\.js/.test(request.url()))
      loginRequests.push(request.url());
  });
  await connectBrowser(page, server);
  expect(loginRequests).toEqual([]);
});

test('restoration recovers when the authenticated workspace module is missing', async ({
  page,
  server,
}) => {
  // Intercept the first import. A reload can reuse WebKit's already loaded module.
  await authenticateBrowser(page, server);
  await page.route('**/ui/assets/workspace-*.js', (route) =>
    route.fulfill({ status: 404, body: 'missing workspace' })
  );
  await page.goto(`${server.url}/ui/`);
  const reload = page.getByRole('button', { name: /화면 다시 불러오기|Reload application/ });
  await expect(reload).toBeVisible();
  await expect(page.getByRole('textbox', { name: /^서버 토큰/ })).toHaveCount(0);
  await page.unroute('**/ui/assets/workspace-*.js');
  await reload.click();
  await expect(page.getByRole('tab', { name: '대화', exact: true })).toBeVisible();
});

test('a missing login module recovers through the independent reload action', async ({
  page,
  server,
}) => {
  await page.route('**/ui/assets/connect-page-*.js', (route) =>
    route.fulfill({ status: 404, body: 'missing login module' })
  );
  await page.goto(`${server.url}/ui/`);
  const reload = page.getByRole('button', { name: /화면 다시 불러오기|Reload application/ });
  await expect(reload).toBeVisible();
  await page.unroute('**/ui/assets/connect-page-*.js');
  await reload.click();
  await expect(page.getByRole('textbox', { name: /^서버 토큰/ })).toBeFocused();
});

test('three file tabs leave HTTP requests available', async ({
  server: fixture,
  page,
  context,
}) => {
  await connectBrowser(page, fixture);
  const peers = [page];
  try {
    for (let index = 0; index < 3; index++) {
      const peer = index === 0 ? page : await context.newPage();
      if (index > 0) {
        peers.push(peer);
        await peer.goto(`${fixture.url}/ui/`);
      }
      await peer.getByRole('tab', { name: '파일', exact: true }).click();
      await expect(peer.getByRole('button', { name: 'sample.go', exact: true })).toBeVisible();
    }
    const result = await page.evaluate(async () => {
      const response = await fetch('/v1/ui/session', { signal: AbortSignal.timeout(3000) });
      const body = await response.json();
      const request = performance
        .getEntriesByName(new URL('/v1/ui/session', location.href).href)
        .at(-1) as PerformanceResourceTiming | undefined;
      return { ok: response.ok, body, protocol: request?.nextHopProtocol };
    });
    expect(result.ok).toBe(true);
    expect(result.body.authenticated).toBe(true);
    if (fixture.url.startsWith('https:')) expect(result.protocol).toBe('h2');
  } finally {
    for (const peer of peers.slice(1)) await peer.close();
  }
});

test('a missing lazy module can recover with an independent reload action', async ({
  page,
  server: fixture,
}) => {
  await page.route('**/ui/assets/workspace-*.js', (route) =>
    route.fulfill({ status: 404, body: 'missing module' })
  );
  // Authenticate without waiting for the deliberately unavailable workspace.
  const { readFile } = await import('node:fs/promises');
  const response = await page.request.post(`${fixture.url}/v1/ui/login`, {
    headers: {
      'X-Meca-UI': '1',
      Origin: fixture.url,
      Authorization: `Bearer ${(await readFile(fixture.tokenFile, 'utf8')).trim()}`,
    },
  });
  expect(response.ok()).toBe(true);
  await page.goto(`${fixture.url}/ui/`);
  const reload = page.getByRole('button', { name: /화면 다시 불러오기|Reload application/ });
  await expect(reload).toBeVisible();
  await page.unroute('**/ui/assets/workspace-*.js');
  await reload.click();
  await expect(page.getByRole('tab', { name: /대화|Chat/, exact: true })).toBeVisible();
});

test('focused tool rows stay mounted while distant history is visible', async ({
  page,
  server: fixture,
}) => {
  await page.route('**/v1/command', (route) => {
    const cmd = route.request().postDataJSON();
    if (cmd.history)
      return route.fulfill({
        json: {
          history: historyPage(
            Array.from({ length: 64 }, (_, index) => ({
              sequence: String(index + 1),
              event: {
                kind: 'tool_succeeded',
                tool: {
                  name: `focus_tool_${index}`,
                  phase: 'TOOL_PHASE_SUCCEEDED',
                  summary: 'fixture',
                },
              },
            }))
          ),
        },
      });
    return route.continue();
  });
  await connectBrowser(page, fixture);
  await create(page);
  await expect
    .poll(() =>
      page
        .locator('[data-testid="workspace-body"]')
        .evaluate((node) => node.scrollHeight > node.clientHeight)
    )
    .toBe(true);
  const trigger = page.locator('[data-testid="tool-disclosure"] > button').first();
  const name = await trigger.evaluate((node) => {
    node.focus();
    return node.textContent;
  });
  await trigger.evaluate((node) => {
    let parent = node.parentElement;
    while (
      parent &&
      !(
        parent.scrollHeight > parent.clientHeight &&
        /auto|scroll/.test(getComputedStyle(parent).overflowY)
      )
    )
      parent = parent.parentElement;
    if (!parent) throw Error('Missing scroll owner');
    parent.scrollTop = parent.scrollHeight;
  });
  await expect.poll(() => page.evaluate(() => document.activeElement?.textContent)).toBe(name);
  const retained = page.locator('[data-testid="tool-entry"]').filter({ hasText: name });
  await expect(retained).toHaveCount(1);
  await expect(retained).not.toBeInViewport();
  await page.keyboard.press('Control+o');
  await expect(retained.locator('[data-testid="tool-disclosure"] > button')).toHaveAttribute(
    'aria-expanded',
    'false'
  );
  await expect(page.getByTestId('tool-content').first()).toBeAttached();
});
