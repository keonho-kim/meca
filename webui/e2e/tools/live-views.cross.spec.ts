// Purpose: Verify live screen selection, identity and dismissal in a running conversation.
// Pattern: Browser interaction with a local two-source fixture.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/pages/workspace/ui/chat/live-views.tsx, internal/serverapi/ui_views_test.go.
import { expect } from '@playwright/test';
import { connectBrowser, create, send, test } from '#e2e/fixture';

test('local screen viewer follows the selected agent and returns focus', async ({
  server,
  page,
}) => {
  const seen: string[] = [];
  await page.route('**/v1/ui/views', (route) => {
    const { id } = route.request().postDataJSON();
    if (!id)
      return route.fulfill({
        json: [
          { id: 'w', name: 'Aria', kind: 'browser' },
          { id: 'd', name: 'Hana', kind: 'desktop' },
        ],
      });
    seen.push(id);
    return route.fulfill({
      path: `${server.home}/fixture.png`,
      contentType: 'image/png',
      headers: { 'X-Meca-Frame': id, 'X-Meca-Pointer': '4,5' },
    });
  });
  await connectBrowser(page, server);
  await create(page);
  await send(page, 'HOLD_FIXTURE');
  const open = page.getByRole('button', { name: '에이전트 화면' });
  await expect(open).toBeVisible();
  expect(seen).toEqual([]);
  await open.click();
  const dialog = page.getByRole('dialog', { name: '에이전트 화면' });
  await expect(dialog.getByRole('img', { name: 'Aria' })).toBeVisible();
  expect(seen).not.toContain('d');
  await page.setViewportSize({ width: 375, height: 750 });
  await dialog.getByRole('button', { name: /Hana/ }).click();
  await expect(dialog.getByRole('img', { name: 'Hana' })).toBeVisible();
  await expect(dialog.locator('[data-slot=agent-pointer]')).toContainText('Hana');
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(open).toBeFocused();
  await page.request.get(`${server.provider}/test/release`);
});
