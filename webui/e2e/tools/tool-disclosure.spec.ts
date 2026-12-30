// Purpose: Keep nested requests and async results inline and independently controlled.
// Pattern: Isolated browser contracts with controlled native detail responses.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/pages/workspace/ui/chat/tool-call.tsx, webui/src/pages/workspace/ui/chat/chat.tsx.

import { expect, type Page } from '@playwright/test';
import {
  type BrowserFixture,
  connectBrowser,
  createInGroup,
  historyPage,
  test,
} from '#e2e/fixture';

async function openConversation(page: Page, fixture: BrowserFixture) {
  await connectBrowser(page, fixture);
  await createInGroup(page);
}

const detailPage = (text: string) => ({
  detail: {
    text,
    totalBytes: String(Buffer.byteLength(text)),
    nextOffset: String(Buffer.byteLength(text)),
    revision: 'a'.repeat(64),
    contentType: 'application/json',
  },
});

test('result and request details load independently on keyboard activation', async ({
  server: fixture,
  page,
}) => {
  const stdout = 'unbroken_output_'.repeat(450);
  const { promise: held, resolve: release } = Promise.withResolvers<void>();
  const views: string[] = [];
  await page.route('**/v1/command', async (route) => {
    const command = route.request().postDataJSON();
    if (command.history) {
      await route.fulfill({
        json: {
          history: historyPage([
            { sequence: '1', message: { role: 'assistant', text: 'Before the tool.' } },
            {
              sequence: '2',
              event: {
                kind: 'tool_succeeded',
                agent: 'reviewer',
                tool: {
                  phase: 'TOOL_PHASE_SUCCEEDED',
                  name: 'execute_command',
                  reference: {
                    sessionId: command.history.sessionId,
                    sequence: '2',
                  },
                },
              },
            },
            {
              sequence: '3',
              event: {
                kind: 'thinking',
                message: { role: 'assistant', thinking: 'Reasoning after the tool.' },
              },
            },
            { sequence: '4', message: { role: 'assistant', text: 'Answer after the tool.' } },
          ]),
        },
      });
    } else if (command.detail) {
      views.push(command.detail.view);
      if (command.detail.view === 'TOOL_RESULT') await held;
      await route.fulfill({
        json: detailPage(
          JSON.stringify(
            command.detail.view === 'TOOL_REQUEST'
              ? { command: 'printf requested-command', path: '/workspace/example' }
              : {
                  stdout,
                  exit_code: 0,
                  command_id: 'execution-metadata',
                  ...Object.fromEntries(
                    Array.from({ length: 200 }, (_, index) => [`field_${index}`, `value_${index}`])
                  ),
                }
          )
        ),
      });
    } else await route.continue();
  });
  try {
    await openConversation(page, fixture);
    const tool = page.locator('[data-testid="tool-entry"]');
    const trigger = tool.locator('[data-testid="tool-disclosure"] > button');
    await expect(trigger).toHaveCount(1);
    await expect(tool.getByRole('button', { name: '요청 원문', exact: true })).toHaveCount(0);
    await expect(page.locator('[data-testid="tool-message"]')).toHaveAccessibleName('reviewer');
    expect(views).toEqual([]);
    await trigger.focus();
    await page.keyboard.press('Tab');
    await page.keyboard.press('Shift+Tab');
    await expect(trigger).toBeFocused();
    await trigger.press('Enter');
    await expect(tool.locator('[data-testid="detail-content"]')).toBeVisible();
    await expect(tool.getByRole('button', { name: '요청 원문', exact: true })).toHaveAttribute(
      'aria-expanded',
      'false'
    );
    expect(views).toEqual(['TOOL_RESULT']);
    release();
    await expect(tool.locator('.astryx-code-block')).toContainText(stdout);
    await expect(tool.getByText('execution-metadata', { exact: true })).toHaveCount(0);
    await tool.getByRole('button', { name: '실행 정보', exact: true }).click();
    await expect(tool).toContainText('execution-metadata');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    const requestToggle = tool.getByRole('button', { name: '요청 원문', exact: true });
    await requestToggle.focus();
    await requestToggle.press('Enter');
    const request = tool.locator('[data-testid="tool-request-content"]');
    await expect(request).toContainText('printf requested-command');
    await expect(request).not.toContainText(stdout);
    await expect(trigger).toHaveAttribute('aria-expanded', 'true');
    await expect(page.getByRole('dialog')).toHaveCount(0);
    await requestToggle.press('Enter');
    await expect(request).toHaveCount(0);
    expect(views).toEqual(['TOOL_RESULT', 'TOOL_REQUEST']);
    await expect(page.getByRole('button', { name: /View complete text|원문 보기/ })).toHaveCount(0);
  } finally {
    release();
  }
});

test('long saved narratives support paging and retry inline', async ({ server: fixture, page }) => {
  const prefix = `Stored narrative page one.\n\n${'paragraph words '.repeat(1500)}`;
  const suffix = 'Stored narrative page two ends here.';
  const offset = String(Buffer.byteLength(prefix));
  let expire = true;
  await page.route('**/v1/command', async (route) => {
    const command = route.request().postDataJSON();
    if (command.history)
      await route.fulfill({
        json: {
          history: historyPage(
            Array.from({ length: 32 }, (_, index) => ({
              sequence: String(index + 1),
              truncated: index === 31,
              message: {
                role: 'assistant',
                text:
                  index === 31
                    ? 'Stored narrative excerpt.'
                    : `History ${index}. ${'history words '.repeat(100)}`,
              },
            }))
          ),
        },
      });
    else if (command.detail) {
      expect(command.detail.view).toBe('TEXT');
      if (command.detail.offset !== '0' && expire) {
        expire = false;
        await route.fulfill({
          json: { error: { code: 'conflict', message: 'Detail revision changed.' } },
        });
        return;
      }
      await route.fulfill({
        json: {
          detail: {
            text: command.detail.offset === '0' ? prefix : suffix,
            totalBytes: String(Buffer.byteLength(prefix + suffix)),
            nextOffset:
              command.detail.offset === '0' ? offset : String(Buffer.byteLength(prefix + suffix)),
            revision: 'b'.repeat(64),
            contentType: 'text/plain',
          },
        },
      });
    } else await route.continue();
  });
  await openConversation(page, fixture);
  const scroller = page.locator('[data-testid="workspace-body"]');
  const detail = page.locator('[data-testid="detail-content"]');
  await expect(detail).toContainText('Stored narrative page one.');
  await scroller.hover();
  await page.mouse.wheel(0, -100000);
  await expect(page.getByText(/^History 0\./)).toBeVisible();
  await page.mouse.wheel(0, 100000);
  await expect(detail).toContainText('Stored narrative page one.');
  await detail.getByRole('button', { name: '다음 페이지', exact: true }).click();
  await detail.getByRole('button', { name: '다시 확인', exact: true }).click();
  await expect(detail).toContainText('Stored narrative page one.');
  await detail.getByRole('button', { name: '다음 페이지', exact: true }).click();
  await expect(detail).toContainText(suffix);
  await detail.getByRole('button', { name: '이전 페이지', exact: true }).click();
  await expect(detail).toContainText('Stored narrative page one.');
  await expect(page.getByRole('dialog')).toHaveCount(0);
});
