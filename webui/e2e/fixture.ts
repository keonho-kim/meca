// Purpose: Prepare the selected browser and isolate each MECA test server and login.
// Pattern: Playwright fixtures and shared behavior actions.
// Usage: Specs request the server fixture and authenticate with connectBrowser as needed.
// Related: webui/e2e/browser-server.ts, webui/playwright.config.ts.

import { execFile } from 'node:child_process';
import { existsSync } from 'node:fs';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { fromBinary, toJson } from '@bufbuild/protobuf';
import { test as base, expect, type Page } from '@playwright/test';
import { type BrowserFixture, withBrowserServer } from '#e2e/server';
import { ReplySchema } from '../src/shared/api/gen/meca/v1/state_pb';

export type { BrowserFixture } from '#e2e/server';

export async function readReply(response: { body(): Promise<Uint8Array> }) {
  return toJson(ReplySchema, fromBinary(ReplySchema, await response.body()));
}

export async function authenticateBrowser(page: Page, fixture: BrowserFixture) {
  // Non-desktop behavior specs must not open a system dialog on the developer machine.
  await page.route('**/v1/ui/pick-folder', (route) => route.fulfill({ status: 503 }));
  const response = await page.request.post(`${fixture.url}/v1/ui/login`, {
    headers: {
      'X-Meca-UI': '1',
      Origin: fixture.url,
      Authorization: `Bearer ${(await readFile(fixture.tokenFile, 'utf8')).trim()}`,
    },
  });
  expect(response.ok(), 'isolated browser authentication').toBe(true);
}

export async function connectBrowser(page: Page, fixture: BrowserFixture) {
  await authenticateBrowser(page, fixture);
  await page.goto(`${fixture.url}/ui/`);
  await expect(page.getByRole('tab', { name: '대화', exact: true })).toBeVisible();
}

export const input = (page: Page) => page.getByLabel('요청 입력', { exact: true });
export function transcriptViewport(page: Page) {
  const scroller = page.locator('[data-testid="workspace-body"]');
  const jump = page.locator('.astryx-chat-layout-scroll-button');
  const gap = () =>
    scroller.evaluate((node) => node.scrollHeight - node.clientHeight - node.scrollTop);
  // A visible tail can still be moving. Check both ends of the actual wheel gesture.
  async function scrollUpFromEnd(distance: number) {
    await expect.poll(gap).toBeLessThan(2);
    await scroller.hover();
    await page.mouse.wheel(0, -distance);
    await expect.poll(gap).toBeGreaterThan(100);
  }
  return { scroller, gap, jump, scrollUpFromEnd };
}

// Active-task badges extend the accessible name; the visible workspace label stays stable.
export const workspaceButton = (page: Page, name: string) =>
  page
    .getByRole('navigation', { name: '작업 공간', exact: true })
    .getByRole('button')
    .filter({ has: page.getByText(name, { exact: true }) });
export function historyPage(items: import('@/shared/api').HistoryItemJson[], before = '0') {
  let through = 0n;
  for (const item of items)
    if (BigInt(item.sequence ?? '0') > through) through = BigInt(item.sequence ?? '0');
  return { items, before, through: String(through) };
}
// Only scenarios starting with an empty conversation use this path.
// Login, restoration and first-message scenarios own those transitions.
export async function openChat(page: Page, server: BrowserFixture) {
  await connectBrowser(page, server);
  return create(page);
}

export async function create(page: Page, workspace = 'alpha') {
  await workspaceButton(page, workspace).click();
  return createInGroup(page, workspace);
}

// Keep the current route until the new conversation is selected.
export async function createInGroup(page: Page, workspace = 'alpha') {
  const group = page.locator('[data-testid="workspace-group"]').filter({
    has: page.getByRole('button').filter({ has: page.getByText(workspace, { exact: true }) }),
  });
  const previous = page.url();
  await group.getByRole('button', { name: '새 대화', exact: true }).click();
  await page.waitForURL((url) => url.href !== previous && url.pathname.includes('/c/session_'));
  await expect(input(page)).toBeEnabled();
  return page.url();
}
export async function send(page: Page, text: string) {
  await input(page).fill(text);
  await page.getByRole('button', { name: /^(전송|보내기)$/, exact: true }).click();
}
export async function openSettings(page: Page) {
  await page.getByRole('button', { name: '설정', exact: true }).click();
  return page.getByRole('dialog', { name: '설정', exact: true });
}

export async function chooseMode(page: Page, mode: 'Single' | 'Team' | 'Swarm') {
  await send(page, '!mode');
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  await dialog.getByRole('radio', { name: mode, exact: true }).click();
  await saveMode(page, mode);
}

export async function saveMode(page: Page, mode: 'Single' | 'Team' | 'Swarm') {
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  const saved = page.waitForResponse(
    (response) =>
      response.url().endsWith('/v1/command') &&
      !!response.request().postDataJSON()?.setSettings?.sessionId
  );
  const save = dialog.getByRole('button', { name: '저장', exact: true });
  await save.click();
  const reply = await readReply(await saved);
  expect(reply.error).toBeUndefined();
  const state = required(reply.state);
  expect(!!state.team).toBe(mode === 'Team');
  expect(!!state.swarm).toBe(mode === 'Swarm');
  await expect(save).not.toHaveAttribute('aria-busy', 'true');
  await dialog.getByRole('button', { name: '닫기', exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByTestId('execution-status')).toContainText(mode);
}

export async function rpc(
  page: Page,
  command: import('@/shared/api').CommandJson,
  workspace = ''
): Promise<import('@/shared/api').ReplyJson> {
  return page.evaluate(
    async ({ command, workspace }) => {
      const response = await fetch('/v1/command', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-Meca-UI': '1' },
        body: JSON.stringify({ ...command, workspaceId: workspace }),
      });
      const reply = await response.json();
      if (reply.error) throw Error(`${reply.error.code}: ${reply.error.message}`);
      return reply;
    },
    { command, workspace }
  );
}

export function required<T>(value: T | null | undefined): T {
  if (value === null || value === undefined) throw new Error('expected browser fixture value');
  return value;
}

function hasLocalChrome() {
  if (process.env.CI || process.env.PLAYWRIGHT_BROWSERS_PATH) return false;
  if (process.platform === 'darwin')
    return existsSync('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome');
  if (process.platform === 'linux') return existsSync('/opt/google/chrome/chrome');
  return (
    process.platform === 'win32' &&
    ['LOCALAPPDATA', 'PROGRAMFILES', 'PROGRAMFILES(X86)'].some((key) => {
      const root = process.env[key];
      return root && existsSync(join(root, 'Google', 'Chrome', 'Application', 'chrome.exe'));
    })
  );
}

export const test = base.extend<{
  server: BrowserFixture;
  archive: boolean;
  externalHost: boolean;
  bundledSkills: boolean;
}>({
  channel: [
    async ({ browserName, playwright }, use) => {
      if (browserName === 'chromium' && hasLocalChrome()) return use('chrome');
      if (!existsSync(playwright[browserName].executablePath())) {
        const cli = fileURLToPath(import.meta.resolve('@playwright/test/cli'));
        await promisify(execFile)(process.execPath, [cli, 'install', '--no-shell', browserName], {
          timeout: 300000,
        });
      }
      await use(browserName === 'chromium' ? 'chromium' : undefined);
    },
    { scope: 'worker', timeout: 310000 },
  ],
  archive: [false, { option: true }],
  bundledSkills: [false, { option: true }],
  externalHost: [false, { option: true }],
  server: async ({ context, archive, externalHost, bundledSkills }, use) =>
    withBrowserServer(
      async (server) => {
        try {
          await use(server);
        } finally {
          await context.close();
        }
      },
      { archive, externalHost, bundledSkills }
    ),
});

export const skillTest = test.extend({ bundledSkills: true });
