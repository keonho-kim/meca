// Purpose: Keep transcript focus paused across late scroll events without pausing composer focus.
// Pattern: Browser regression over a gated reasoning stream.
// Usage: Run with the portable chat browser tests.
// Related: webui/src/pages/workspace/ui/chat/chat.tsx, docs/webui-patches.md.
import { expect } from '@playwright/test';
import { connectBrowser, create, input, send, test } from '#e2e/fixture';

test('transcript focus pauses following until the reader resumes it', async ({ page, server }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await connectBrowser(page, server);
  await create(page);
  await send(page, 'LONG_THINKING_FIXTURE');
  const thinking = page.locator('[data-testid="live-output"] [data-testid="thinking"]');
  await expect(thinking).toContainText('First reasoning tail');
  const scroller = page.locator('[data-testid="workspace-body"]');
  const gap = () =>
    scroller.evaluate((node) => node.scrollHeight - node.clientHeight - node.scrollTop);
  await expect.poll(gap).toBeLessThan(12);
  const trigger = thinking.getByRole('button', { name: '추론', exact: true });
  await trigger.evaluate((node: HTMLElement) => node.focus({ preventScroll: true }));
  // A delayed scrollend at the old bottom must not undo the explicit reading pause.
  await scroller.evaluate((node) => node.dispatchEvent(new Event('scrollend')));
  await page.request.post(`${server.provider}/test/expand-thinking`);
  await expect(thinking).toContainText('Second reasoning tail');
  await expect.poll(gap).toBeGreaterThan(100);
  const jump = page.locator('.astryx-chat-layout-scroll-button');
  await expect(jump).not.toHaveAttribute('inert');
  await jump.getByRole('button').click();
  await expect.poll(gap).toBeLessThan(2);
  await input(page).focus();
  await page.request.post(`${server.provider}/test/finish-thinking`);
  await expect(thinking).toContainText('Third reasoning tail');
  await expect.poll(gap).toBeLessThan(2);
  await page.getByRole('button', { name: '작업 중지', exact: true }).click();
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeHidden();
  await expect.poll(gap).toBeLessThan(2);
  await expect(jump).toHaveAttribute('inert', '');
});
