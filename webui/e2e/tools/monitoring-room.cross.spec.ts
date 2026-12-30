// Purpose: Exercise the native meeting gallery, focused views and the shared automatic-open setting.
// Pattern: Native launch and surface fixtures over the real embedded UI.
// Usage: Run with Playwright in Chromium, Firefox and WebKit.
// Related: webui/src/pages/monitor/ui/room.tsx, internal/serverapi/ui_desktop_test.go.
import { expect } from '@playwright/test';
import { connectBrowser, openSettings, test } from '#e2e/fixture';

test('one native room follows browser and desktop views and restores the gallery', async ({
  page,
  server,
}) => {
  const desktop = { id: 'b', name: 'Hana', kind: 'desktop', revision: 1 };
  const views = [
    { id: 'a', name: 'Aria', kind: 'browser' },
    desktop,
    { id: 'c', name: 'Aria', kind: 'desktop' },
    { id: 'd', name: 'Ren', kind: 'browser' },
  ];
  let enabled = true;
  let revision = 1;
  let language = 'ko';
  const captured = new Set<string>();
  await page.route('**/v1/ui/session', async (route) => {
    const response = await route.fetch();
    await route.fulfill({
      response,
      json: { ...(await response.json()), desktopTheme: 'system', views: true },
    });
  });
  await page.route('**/v1/ui/monitor', (route) => {
    const request = route.request().postDataJSON();
    switch (request.action) {
      case 'configure':
        enabled = request.enabled;
        return route.fulfill({ json: enabled });
      case 'status':
        return route.fulfill({ json: enabled });
      case 'list':
        if (route.request().headers()['x-meca-views'] === String(revision))
          return route.fulfill({ status: 204 });
        return route.fulfill({
          json: views,
          headers: { 'X-Meca-Views': String(revision), 'X-Meca-Language': language },
        });
      case 'capture':
        captured.add(request.id);
        if (route.request().headers()['x-meca-frame'] === request.id)
          return route.fulfill({ status: 204, headers: { 'X-Meca-Frame': request.id } });
        return route.fulfill({
          path: `${server.home}/fixture.png`,
          contentType: 'image/png',
          headers: { 'X-Meca-Frame': request.id, 'X-Meca-Pointer': '4,5' },
        });
      default:
        return route.fulfill({ status: 400 });
    }
  });
  await page.setViewportSize({ width: 1120, height: 730 });
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await connectBrowser(page, server);
  await openSettings(page);
  const settings = page.getByRole('dialog', { name: '설정', exact: true });
  await settings.getByRole('button', { name: '확장', exact: true }).click();
  const toggle = settings.getByRole('switch', { name: '모니터링 룸 자동 열기' });
  await expect(toggle).toBeChecked();
  await toggle.click();
  await expect(toggle).not.toBeChecked();
  expect(enabled).toBe(false);
  await page.goto(`${server.url}/ui/?monitor=1`);
  const tiles = page.locator('[data-slot="room-tile"]');
  await expect(tiles).toHaveCount(4);
  await expect(tiles.nth(0)).toContainText('브라우저');
  await expect(tiles.nth(1)).toContainText('데스크톱');
  await expect(page.getByRole('img', { name: 'Aria' })).toHaveCount(2);
  const hana = page.getByRole('img', { name: 'Hana' });
  await hana.dblclick();
  await expect(tiles).toHaveCount(1);
  await expect(hana).toBeVisible();
  captured.clear();
  desktop.revision = ++revision;
  await expect.poll(() => Array.from(captured)).toEqual(['b']);
  await expect(hana).toBeVisible();
  language = 'de';
  revision++;
  await expect(page.locator('html')).toHaveAttribute('lang', 'de-DE');
  await expect(tiles).toHaveCount(1);
  await expect(hana).toBeVisible();
  language = 'ko';
  revision++;
  await expect(page.locator('html')).toHaveAttribute('lang', 'ko-KR');
  await page.keyboard.press('Escape');
  await expect(tiles).toHaveCount(4);
  await tiles.nth(1).getByRole('button').press('Enter');
  await expect(tiles).toHaveCount(1);
  views.splice(1, 1);
  revision++;
  await expect(tiles).toHaveCount(3);
  await page.setViewportSize({ width: 375, height: 430 });
  await expect(tiles).toHaveCount(2);
  await page.getByRole('button', { name: '다음 페이지' }).click();
  await expect(tiles).toHaveCount(1);
  await expect(page.getByRole('img', { name: 'Ren' })).toBeVisible();
});
