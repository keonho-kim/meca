// Purpose: Check steering, attributed activity and recovery for a running Swarm.
// Pattern: Browser integration with a deterministic child question and parent reply.
// Usage: bun run test:e2e e2e/team/swarm-board.cross.spec.ts.
// Related: cmd/meca/ui_team_provider_test.go.
import { expect } from '@playwright/test';
import { chooseMode, connectBrowser, input, rpc, send, test, workspaceButton } from '#e2e/fixture';

test('Swarm keeps a worker question and the parent reply across reload', async ({
  server: fixture,
  page,
}) => {
  await connectBrowser(page, fixture);
  await workspaceButton(page, 'alpha').click();
  await chooseMode(page, 'Team');
  await chooseMode(page, 'Swarm');
  await expect(page).toHaveURL(/\/c\/session_/);
  const mode = page.getByTestId('swarm-status');
  await expect(mode).toContainText('준비됨');
  await expect.poll(async () => !!(await rpc(page, { state: {} })).state?.team).toBe(false);
  await send(page, 'SWARM_DASHBOARD_FIXTURE');
  await expect(mode).toContainText('Inspect the API');
  await expect(mode).toContainText('1/2');
  await expect(page.getByTestId('chat-content')).toContainText('하위 작업 2개를 위임했습니다');
  const board = page.getByRole('region', { name: 'Swarm 보드' });
  const log = board.getByRole('group', { name: '활동', exact: true });
  const receiving = log.getByRole('button').filter({ hasText: '실행 중' });
  await expect(receiving).toHaveCount(1);
  const notice = log.getByText(/\w+ → @parent · .*Which route/);
  await expect(notice).toBeVisible();
  const toggle = page.getByRole('button', { name: 'Swarm 보드', exact: true });
  await input(page).fill('pending draft');
  await page.keyboard.press('F2');
  await expect(board).toBeHidden();
  await expect(toggle).toHaveAttribute('aria-pressed', 'false');
  await expect(input(page)).toContainText('pending draft');
  await page.keyboard.press('F3');
  await expect(board).toBeVisible();
  await expect.poll(() => board.evaluate((el) => el.contains(document.activeElement))).toBe(true);
  await page.keyboard.press('ArrowDown');
  await expect(log.getByRole('button').last()).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(log.getByRole('button').first()).toBeFocused();
  await page.keyboard.press('F3');
  await expect(input(page)).toBeFocused();
  await expect(input(page)).toContainText('pending draft');
  const progress = page.getByText('Keep route version 42.', { exact: true });
  await expect(progress).toBeVisible();
  await input(page).fill('Which version is active?');
  await input(page).press('Enter');
  const steer = page.getByText('Which version is active?', { exact: true });
  await expect(steer).toHaveCount(1);
  await expect(page.getByText('Version 42 is active.', { exact: true })).toBeVisible();
  const transcript = page.getByTestId('chat-content');
  const order =
    /Keep route version 42\.[\s\S]*Which version is active\?[\s\S]*Version 42 is active\./;
  await expect(transcript).toContainText(order);
  const follow = board.getByRole('button', { name: '최신 활동 따라가기' });
  await follow.click();
  await expect(follow).toHaveAttribute('aria-pressed', 'false');
  await follow.click();
  await expect(follow).toHaveAttribute('aria-pressed', 'true');
  await page.reload();
  await expect(page.getByTestId('chat-content')).toContainText('하위 작업 2개를 위임했습니다');
  await expect(steer).toHaveCount(1);
  await expect(transcript).toContainText(order);
  const roster = mode.getByRole('group', { name: '업무 배정', exact: true });
  await expect(roster).toContainText('Inspect the API');
  await expect(log).not.toContainText(/응답 생성 중|codemode|KiB/);
  await expect(receiving).toHaveCount(1);
  await expect(log.getByRole('button')).toHaveCount(2);
  await expect(progress).toBeVisible();
  await roster.getByRole('button').first().click();
  await expect(roster).toContainText('Verify routes');
  await expect(roster).toContainText('End of assignment');
  await toggle.click();
  await expect(board).toBeHidden();
  await toggle.click();
  await expect(roster).toContainText('End of assignment');
  await board.getByRole('button', { name: '접기', exact: true }).click();
  await expect(roster.getByRole('button')).toHaveCount(1);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(notice).toBeVisible();
  const stop = page.getByRole('button', { name: '작업 중지', exact: true });
  await stop.click();
  await expect(stop).toBeHidden();
  await expect(board).toContainText('일시 중단 1');
  await page.reload();
  await expect(board).toContainText('일시 중단 1');
  await chooseMode(page, 'Single');
  await expect(mode).toHaveCount(0);
});
