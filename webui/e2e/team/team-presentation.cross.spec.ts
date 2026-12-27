// Purpose: Keep real team contributions and public speech out of measurement and notice surfaces.
// Pattern: Browser-to-engine contract regression through native tools and persisted history.
// Usage: Run through the Playwright browser suite.
// Related: cmd/meca/ui_team_provider_test.go, webui/src/pages/workspace/ui/chat/team-work-row.tsx.
import { expect } from '@playwright/test';
import { chooseMode, connectBrowser, create, historyPage, send, test } from '#e2e/fixture';

test('team work and final speech retain their own rows through persistence and reconnect', {
  tag: '@smoke',
}, async ({ server: fixture, page }) => {
  await connectBrowser(page, fixture);
  await create(page);
  await chooseMode(page, 'Team');
  await send(page, 'TEAM_PRESENTATION_FIXTURE: verify the API together and report.');
  await expect(page.locator('[data-testid="completion-row"]')).toHaveCount(1);
  const contributions = page
    .locator('[data-testid="team-contribution"]')
    .filter({ hasText: 'TEAM_WORK_PROSE_CANARY' });
  await expect(contributions).toHaveCount(2);
  await expect(page.locator('[data-testid="chat-content"]')).toContainText(
    'TEAM_FINAL_RESPONSE_CANARY'
  );
  await expect(page.locator('[data-testid="completion-row"]')).not.toContainText(
    /CANARY|TEAM_PRESENTATION/
  );
  await expect(
    page.locator('[data-testid="chat-notice"]').filter({ hasText: /CANARY|TEAM_PRESENTATION/ })
  ).toHaveCount(0);
  await expect(
    page.locator('[data-testid="live-output"] [data-testid="team-contribution"]')
  ).toHaveCount(0);
  await page.reload();
  await expect(contributions).toHaveCount(2);
  await expect(page.locator('[data-testid="completion-row"]')).toHaveCount(1);
  await expect(page.locator('[data-testid="completion-row"]')).not.toContainText(
    /CANARY|TEAM_PRESENTATION/
  );
});

test('team replies and forwards keep their public audience and distinguish dispatch from file I/O', async ({
  page,
  server,
}) => {
  await page.route('**/v1/command', (route) => {
    if (!route.request().postDataJSON().history) return route.continue();
    return route.fulfill({
      json: {
        history: historyPage([
          {
            sequence: '1',
            event: {
              agent: 'Ren',
              runId: 'r',
              kind: 'tool_succeeded',
              tool: { executionId: 'c', name: 'codemode', phase: 'TOOL_PHASE_SUCCEEDED' },
            },
          },
          {
            sequence: '2',
            event: {
              agent: 'Ren',
              runId: 'r',
              kind: 'tool_succeeded',
              tool: {
                executionId: 'd',
                parentExecutionId: 'c',
                name: 'delegate',
                effect: { kind: 'delegated', count: 4 },
                phase: 'TOOL_PHASE_SUCCEEDED',
              },
            },
          },
          {
            sequence: '3',
            event: {
              kind: 'team_discussion',
              agent: 'Ren',
              message: {
                role: 'assistant',
                text: 'Check the route.',
                team: { replyTo: '1', replyAuthor: 'Hana', mentions: ['Hana', 'Joe', 'Ren'] },
              },
            },
          },
          {
            sequence: '4',
            event: {
              kind: 'team_discussion',
              agent: 'Joe',
              message: {
                role: 'assistant',
                text: 'See the review.',
                team: { forward: '3', forwardAuthor: 'Ren', mentions: ['Hana'] },
              },
            },
          },
        ]),
      },
    });
  });
  await connectBrowser(page, server);
  await create(page);
  const chat = page.getByTestId('chat-content');
  await expect(chat.getByTestId('command-run')).toContainText('하위 작업 4개를 위임했습니다');
  await expect(chat).toContainText('답장 → @Hana, @Joe');
  await expect(chat).toContainText('@Ren → @Hana');
  await expect(chat).toContainText('See the review.');
  await page.reload();
  await expect(chat).toContainText('@Ren → @Hana');
});
