// Purpose: Verify independent, revision-bound paging of command results and requests.
// Pattern: Real disclosure UI with a synthetic stored command.
// Usage: Playwright tool details scenarios.
// Related: webui/src/pages/workspace/ui/chat/structured-tool.tsx, internal/serverapi/detail/fields.go.
import { expect, type Page } from '@playwright/test';
import { historyPage, openChat, test } from '#e2e/fixture';
import type { DetailRequestJson, ReplyJson } from '@/shared/api';

async function commandHistory(
  page: Page,
  detail: (request: DetailRequestJson) => NonNullable<ReplyJson['detail']>
) {
  await page.route('**/v1/command', async (route) => {
    const command = route.request().postDataJSON();
    if (command.history) {
      return route.fulfill({
        json: {
          history: historyPage([
            {
              sequence: '1',
              event: {
                kind: 'tool_succeeded',
                tool: {
                  name: 'execute_command',
                  phase: 'TOOL_PHASE_SUCCEEDED',
                  reference: { sessionId: command.history.sessionId, sequence: '1' },
                },
              },
            },
          ]),
        },
      });
    }
    if (command.detail) return route.fulfill({ json: { detail: detail(command.detail) } });
    return route.continue();
  });
}

test('large tool fields page independently and release their disclosures on collapse', async ({
  server: fixture,
  page,
}) => {
  await commandHistory(page, (source) => {
    const second = source.offset !== '0';
    if (second) expect(source.revision).toBe('c'.repeat(64));
    const text = source.listFields
      ? '["stdout","stderr","exit_code"]'
      : source.field === 'stdout'
        ? second
          ? 'Second stdout page.'
          : 'First stdout page.'
        : source.field === 'stderr'
          ? 'No stderr.'
          : source.field
            ? '0'
            : '{"stdout":"incomplete raw fragment';
    const more = !source.listFields && (!source.field || (source.field === 'stdout' && !second));
    return {
      text,
      totalBytes: more ? '90000' : String(second ? 90000 : text.length),
      nextOffset: more ? '32768' : String(second ? 90000 : text.length),
      revision: (source.field ? 'c' : 'a').repeat(64),
      contentType: source.field ? 'text/plain' : 'application/json',
    };
  });
  await openChat(page, fixture);
  const trigger = page.locator('[data-testid="tool-disclosure"] > button').first();
  await trigger.click();
  await expect(page.getByText('First stdout page.', { exact: true })).toBeVisible();
  await expect(page.getByText('No stderr.', { exact: true })).toBeVisible();
  await expect(page.getByText('incomplete raw fragment', { exact: false })).toHaveCount(0);
  await page.getByRole('button', { name: '다음 페이지', exact: true }).click();
  await expect(page.getByText('Second stdout page.', { exact: true })).toBeVisible();
  await trigger.click();
  await expect(page.locator('[data-testid="detail-content"]')).toHaveCount(0);
});

test('request pages load on demand and release on collapse', async ({ page, server: fixture }) => {
  const first = `{"content":"${'request content '.repeat(1900)}first-page-end`,
    second = 'last-request-page"}',
    revision = 'c'.repeat(64);
  const reads: { offset: string; revision?: string }[] = [];
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText: async (text: string) => Object.assign(window, { copiedRequest: text }) },
    });
  });
  await commandHistory(page, (source) => {
    const request = source.view === 'TOOL_REQUEST';
    if (request) {
      expect(source.limit).toBe(32768);
      reads.push({ offset: source.offset ?? '', revision: source.revision });
    }
    const text = request ? (source.offset === '0' ? first : second) : '{"stdout":"Visible result"}';
    const total = request ? first.length + second.length : text.length;
    return {
      text,
      revision,
      totalBytes: String(total),
      nextOffset: String(request && source.offset === '0' ? first.length : total),
      contentType: 'application/json',
    };
  });
  await openChat(page, fixture);
  const tool = page.locator('[data-testid="tool-entry"]');
  const outer = tool.locator('[data-testid="tool-disclosure"] > button');
  await outer.click();
  await expect(tool).toContainText('Visible result');
  expect(reads).toEqual([]);
  const toggle = tool.getByRole('button', { name: '요청 원문', exact: true });
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await toggle.click();
  const viewport = tool.locator('[data-testid="tool-request-content"]');
  await expect(viewport).toContainText('request content');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await viewport
    .getByRole('group', { name: '원문 범위', exact: true })
    .getByRole('button', { name: '다음 페이지', exact: true })
    .click();
  await expect(viewport).toContainText(second);
  expect(reads).toEqual([{ offset: '0' }, { offset: String(first.length), revision }]);
  await viewport.locator('.astryx-code-block').hover();
  await viewport.getByRole('button', { name: /복사|Copy/ }).click();
  expect(
    await page.evaluate(() => (window as unknown as { copiedRequest: string }).copiedRequest)
  ).toBe(second);
  await outer.click();
  await expect(viewport).toHaveCount(0);
  await outer.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  await toggle.click();
  await expect(viewport).toContainText('request content');
  expect(reads.at(-1)?.offset).toBe('0');
  expect(reads).toHaveLength(3);
});
