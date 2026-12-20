// Purpose: Confirm a running child can notify the parent and keep its attributed activity on reconnect.
// Pattern: Browser-to-engine integration using the deterministic Swarm provider.
// Usage: bun run test:e2e --project=chromium e2e/team/swarm-board.spec.ts.
// Related: cmd/meca/ui_team_provider_test.go.
import { expect } from '@playwright/test';
import { chooseMode, connectBrowser, create, send, test } from '#e2e/fixture';

test('a child shares its contract before completion', async ({ server, page }) => {
  await connectBrowser(page, server);
  await create(page);
  await chooseMode(page, 'Swarm');
  await send(page, 'SWARM_DASHBOARD_FIXTURE');
  const notice = page
    .locator('[data-slot="swarm-log"]')
    .getByText(/\w+ → @parent · .*Routes ready/);
  await expect(notice).toBeVisible();
  await expect(page.getByText('Parent received the route contract.').first()).toBeVisible();
  await page.reload();
  await expect(notice).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(notice).toBeVisible();
  await page.getByRole('button', { name: '작업 중지', exact: true }).click();
});
