// Purpose: Navigate read-only palette branches and edit ordered server arguments.
// Pattern: Browser journeys with an isolated workspace and a controlled MCP tool page.
// Usage: Playwright Chromium runs this alongside the portable composer shortcuts.
// Related: webui/src/pages/workspace/ui/composer/composer-palette.tsx, webui/src/pages/workspace/ui/settings/mcp-arguments.tsx.
import { expect } from '@playwright/test';
import { connectBrowser, create, input, send, skillTest, test } from '#e2e/fixture';

skillTest(
  'a linked skill reference can be previewed and inserted into the current draft',
  async ({ page, server }) => {
    await connectBrowser(page, server);
    await create(page);
    const draft = input(page);
    await draft.fill('Keep this draft ');
    await draft.press('Control+k');
    await page.getByRole('button', { name: '스킬 목록 보기' }).click();
    await page.getByRole('option').filter({ hasText: '$architecture' }).click();
    await page.getByRole('option').filter({ hasText: 'references/foundation.md' }).click();
    await expect(page.getByText(/Eliminate candidates/)).toBeVisible();
    await page.getByRole('button', { name: 'Streaming', exact: true }).click();
    await expect(page.getByText('references/streaming.md', { exact: true })).toBeVisible();
    await page.getByRole('button', { name: '이전', exact: true }).click();
    await page.getByRole('button', { name: '참고자료 삽입' }).click();
    await expect(draft).toContainText('Keep this draft');
    await expect(draft).toContainText('architecture');
    await expect(draft).toContainText('references/foundation.md');
    await expect(draft).toBeFocused();
  }
);

test('STDIO rows preserve argument boundaries and the palette lists tools without calling one', async ({
  page,
  server,
}) => {
  await connectBrowser(page, server);
  await create(page);
  const seen: string[] = [];
  let args: string[] = [];
  await page.route('**/v1/command', async (route) => {
    const mcp = route.request().postDataJSON().mcp;
    if (!mcp) return route.continue();
    seen.push(mcp.action);
    if (mcp.action === 'save') args = mcp.args;
    if (mcp.action === 'tools/list') {
      return route.fulfill({
        json: {
          mcp: {
            resultJson: JSON.stringify({
              tools: [{ name: 'read_notes', description: 'Find a saved note' }],
            }),
          },
        },
      });
    }
    return route.continue();
  });
  await send(page, '!mcp');
  await page.getByText('MCP 서버 추가', { exact: true }).click();
  await page.getByRole('button', { name: 'STDIO' }).click();
  const form = page.getByRole('dialog');
  await form.getByRole('textbox', { name: '이름' }).fill('sample');
  await form.getByRole('textbox', { name: '명령어' }).fill('echo');
  const add = form.getByRole('button', { name: '항목 추가' });
  await add.click();
  await form.getByRole('textbox', { name: /인수/ }).first().fill('two words');
  await add.click();
  await form.getByRole('button', { name: '인수 (JSON)' }).click();
  const json = form.getByRole('textbox', { name: '인수 (JSON)' });
  expect(JSON.parse(await json.inputValue())).toEqual(['two words', '']);
  await json.fill('["two words","--flag",""]');
  await form.getByRole('button', { name: '행별 편집' }).click();
  const move = form.getByRole('button', { name: '항목 1 순서 변경' });
  await move.press('Space');
  await move.press('ArrowDown');
  await page.keyboard.press('Escape');
  await form.getByRole('button', { name: '저장', exact: true }).click();
  await expect(form.getByText('sample', { exact: true })).toBeVisible();
  expect(args).toEqual(['--flag', 'two words', '']);
  await page.keyboard.press('Escape');
  const draft = input(page);
  await draft.fill('Check ');
  await draft.press('Control+k');
  await page.getByRole('button', { name: 'MCP 서버 탐색' }).click();
  await page.getByRole('option').filter({ hasText: 'sample' }).click();
  expect(seen).not.toContain('tools/list');
  await page.getByRole('option').filter({ hasText: 'tools/list' }).click();
  await page.getByRole('option').filter({ hasText: 'read_notes' }).click();
  await page.getByRole('button', { name: '초안에 삽입' }).click();
  await expect(draft).toContainText('Check');
  await expect(draft).toContainText('read_notes');
  expect(seen).not.toContain('tools/call');
});
