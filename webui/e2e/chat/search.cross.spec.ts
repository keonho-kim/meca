// Purpose: Verify search jumps across a paged conversation.
// Pattern: Portable archive and history read checks.
// Usage: Run the chat browser suite.
// Related: internal/serverapi/history_search.go, webui/src/pages/workspace/ui/chat/chat.tsx.
import { expect } from '@playwright/test';
import { connectBrowser, required, rpc, test } from '#e2e/fixture';

const archiveTest = test.extend({ archive: true });

archiveTest(
  'search reaches saved messages outside the mounted transcript',
  async ({ page, server: fixture }) => {
    await connectBrowser(page, fixture);
    const { workspaces } = await rpc(page, { listWorkspaces: {} });
    const workspace = workspaces?.defaultId;
    expect(workspace).toBeTruthy();
    await page.goto(`${fixture.url}/ui/w/${workspace}/c/${required(fixture.archiveSession)}`);
    await expect(page.getByText('Archive message 299', { exact: true })).toBeVisible();
    const target = 'Archive message 250';
    await expect(page.getByText(target, { exact: true })).toHaveCount(0);
    const trigger = page
      .getByTestId('workspace-header')
      .getByRole('button', { name: '대화 검색', exact: true });
    await expect(trigger).toBeInViewport();
    await trigger.click();
    const search = page.getByRole('dialog', { name: '대화 검색', exact: true });
    await search.getByRole('searchbox', { name: /^대화 검색/ }).fill(target);
    await search.getByRole('button', { name: '검색', exact: true }).click();
    const match = search.getByRole('button', { name: target, exact: true });
    const more = search.getByRole('button', { name: '다음 구간 검색', exact: true });
    for (let pageIndex = 0; pageIndex < 4 && !(await match.isVisible()); pageIndex++) {
      await expect(more).toBeEnabled();
      const searched = page.waitForResponse(
        (response) =>
          response.url().endsWith('/v1/command') &&
          !!response.request().postDataJSON()?.searchHistory?.cursor
      );
      await more.click();
      await (await searched).finished();
    }
    await expect(match).toBeVisible();
    await match.click();
    await expect(search).toBeHidden();
    await expect(page.getByText(target, { exact: true })).toBeVisible();
    await expect(
      page.getByRole('button', { name: '최신 메시지로 이동', exact: true })
    ).toBeVisible();
  }
);
