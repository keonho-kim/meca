// Purpose: Verify one row per real command and distinct reasoning, response and completion surfaces.
// Pattern: Browser-to-engine presentation regression.
// Usage: Run through the Playwright browser suite.
// Related: cmd/meca/ui_tool_provider_test.go, webui/src/pages/workspace/model/timeline/live-timeline.ts.

import { expect } from '@playwright/test';
import { connectBrowser, createInGroup, send, test } from '#e2e/fixture';

test('repeated commands never duplicate messages or become completion metadata', async ({
  server: fixture,
  page,
}) => {
  await connectBrowser(page, fixture);
  await createInGroup(page);
  await send(page, 'REPEATED_TOOL_FIXTURE');
  const tools = page.getByTestId('command-run');
  await expect(page.getByText('Before first command.', { exact: true })).toBeVisible();
  await page.request.get(`${fixture.provider}/test/tool-sequence/1`);
  await expect(page.getByText('Before second command.', { exact: true })).toBeVisible();
  await expect(tools).toHaveCount(1);
  const heading = tools.locator(':scope > button');
  await expect(heading).toHaveAttribute('aria-expanded', 'false');
  await heading.click();
  await expect(heading).toHaveAttribute('aria-expanded', 'true');
  await page.reload();
  await expect(page.getByText('Before second command.', { exact: true })).toBeVisible();
  await expect(tools).toHaveCount(1);
  await expect(heading).toHaveAttribute('aria-expanded', 'false');
  await page.keyboard.press('Control+o');
  await expect(heading).toHaveAttribute('aria-expanded', 'true');
  await page.request.get(`${fixture.provider}/test/tool-sequence/2`);
  await expect(page.getByText('Final response outside statistics.', { exact: true })).toBeVisible();
  await expect(tools).toHaveCount(2);
  await expect(heading.last()).toHaveAttribute('aria-expanded', 'true');
  await heading.first().click();
  await expect(heading.last()).toHaveAttribute('aria-expanded', 'true');
  await expect(tools.first()).toContainText('명령어가 실행되었습니다');
  await page.request.get(`${fixture.provider}/test/tool-sequence/3`);
  await expect(page.locator('[data-testid="completion-summary"]')).toContainText('입력 32');
  await expect(page.locator('[data-testid="completion-row"]')).not.toContainText('command.');
  await expect(page.locator('[data-testid="completion-row"]')).not.toContainText('Final response');
  for (const text of [
    'Before first command.',
    'Before second command.',
    'Final response outside statistics.',
  ]) {
    await expect(page.getByText(text, { exact: true })).toHaveCount(1);
  }
});
