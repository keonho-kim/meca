// Purpose: Verify real parallel runtime calls render under one agent heading after persistence and reload.
// Pattern: Browser-to-engine grouping and completion contracts.
// Usage: Run through the Playwright browser suite.
// Related: cmd/meca/ui_parallel_provider_test.go, webui/src/pages/workspace/ui/chat/tool-call.tsx.
import { expect } from '@playwright/test';
import { connectBrowser, create, send, test } from '#e2e/fixture';

test('one parallel wave has one agent heading, independent tool disclosures and typed final metrics', async ({
  server: fixture,
  page,
}) => {
  await connectBrowser(page, fixture);
  await create(page);
  await send(page, 'PARALLEL_FIXTURE');
  await expect(page.getByText('Parallel fixtures inspected.', { exact: true })).toBeVisible();
  const tools = page.locator('[data-testid="tool-message"]');
  const summary = tools.getByTestId('command-run').getByRole('button').first();
  await expect(summary).toContainText('명령어 2개');
  await expect(summary).toContainText('종료 코드 7');
  await summary.click();
  const commands = tools.getByRole('button', { name: /execute_command$/ });
  await expect(commands).toHaveCount(2);
  const code = tools.locator('[data-testid="tool-entry"]').filter({ hasText: '실행 코드' });
  await code.getByRole('button', { name: '완료 실행 코드', exact: true }).click();
  await code.getByRole('button', { name: '요청 원문', exact: true }).click();
  await expect(code.locator('[data-testid="tool-request-content"]')).toContainText('Promise.all');
  await expect(tools.getByText('MECA', { exact: true })).toHaveCount(1);
  // Code Mode can hold only references. Each command owns its original result.
  for (const command of await commands.all()) await command.click();
  const results = tools
    .getByTestId('tool-entry')
    .filter({ has: page.getByRole('button', { name: /execute_command$/ }) })
    .getByTestId('tool-content');
  await expect(results).toHaveCount(2);
  const first = results.filter({ hasText: 'parallel-first' });
  await first.getByRole('button', { name: '실행 정보' }).click();
  await expect(first).toContainText(/(?:종료 코드|exit_code)[^0-9]*7/);
  await expect(results.filter({ hasText: 'parallel-second' })).toBeVisible();
  const metrics = page.locator('[data-testid="completion-summary"]');
  await expect(metrics).toContainText('입력 64');
  await expect(metrics).toContainText('출력 128');
  await expect(metrics).not.toContainText('완료');
  await expect(metrics).not.toContainText('Parallel fixtures inspected.');
  await page.reload();
  await summary.click();
  await expect(code.getByRole('button', { name: '완료 실행 코드', exact: true })).toBeVisible();
  await expect(commands).toHaveCount(2);
});

test('a skipped write remains distinct from a failed edit after reload', async ({
  server: fixture,
  page,
}) => {
  await connectBrowser(page, fixture);
  await create(page);
  await send(page, 'SKIP_PARALLEL_FIXTURE');
  await expect(page.getByText('Parallel fixtures inspected.', { exact: true })).toBeVisible();
  const skipped = page.getByRole('button', { name: /write_file · 건너뜀/ });
  const summary = page.getByTestId('command-run').getByRole('button').first();
  await summary.click();
  await skipped.click();
  await expect(page.getByTestId('tool-content')).toContainText('skipped');
  await page.reload();
  await summary.click();
  await expect(skipped).toBeVisible();
});
