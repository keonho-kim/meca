// Purpose: Check the app-only first offer, deferred setup and a partial installation.
// Pattern: Isolated host boundary with real UI and controlled extension replies.
// Usage: Run with the same browsers as the other settings contracts.
// Related: internal/serverapi/ui_desktop_test.go, webui/src/pages/workspace/ui/settings/extensions.tsx.
import { expect } from '@playwright/test';
import { connectBrowser, openSettings, test } from '#e2e/fixture';

function catalog(browser: string, desktop: string, vm?: string) {
  return {
    items: [
      { id: 'browser', label: 'Agent Browser', description: 'extWeb', state: browser },
      { id: 'desktop', label: 'Agent Desktop', description: 'extApp', state: desktop },
      ...(vm
        ? [
            {
              id: 'macos-vm',
              label: 'macOS VM',
              description: 'extVM',
              state: vm,
              requires: 'desktop',
              experimental: true,
            },
          ]
        : []),
    ],
  };
}

test('native users can defer, install only missing tools and check access again', async ({
  page,
  server,
}) => {
  let prompted = false,
    guided = false;
  let browser = 'missing',
    desktop = 'missing';
  const attempts: string[][] = [];
  await page.route('**/v1/ui/session', async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), desktopTheme: 'system' } });
  });
  await page.route('**/v1/ui/extensions', async (route) => {
    const { action, names } = route.request().postDataJSON();
    const offer = action === 'welcome' && !prompted;
    if (offer) prompted = true;
    if (action === 'guide') guided = true;
    if (action === 'status' && guided) desktop = 'installed';
    if (action === 'install') {
      attempts.push(names);
      browser = 'installed';
      if (attempts.length === 1)
        return route.fulfill({ json: { ...catalog(browser, desktop), failed: ['desktop'] } });
      desktop = 'permission';
    }
    await route.fulfill({ json: { ...catalog(browser, desktop), offer } });
  });
  await page.setViewportSize({ width: 375, height: 740 });
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await connectBrowser(page, server);
  const offer = page.getByRole('dialog', { name: '어떤 도구를 추가할까요?' });
  await expect(offer.getByRole('checkbox', { name: 'Agent Browser' })).not.toBeChecked();
  await offer.getByRole('button', { name: '나중에' }).click();
  await expect(offer).toBeHidden();
  expect(attempts).toEqual([]);
  await page.setViewportSize({ width: 1200, height: 820 });
  await page.reload();
  const dialog = await openSettings(page);
  await dialog.getByRole('button', { name: '확장', exact: true }).click();
  const pick = (name: string) => dialog.getByRole('checkbox', { name });
  await pick('Agent Browser').check();
  await pick('Agent Desktop').check();
  const install = dialog.getByRole('button', { name: '선택 항목 설치' });
  await install.click();
  await expect(dialog.getByText(/준비에 실패했습니다/)).toBeVisible();
  await expect(pick('Agent Browser')).toHaveCount(0);
  await expect(pick('Agent Desktop')).toBeChecked();
  await install.click();
  await dialog.getByRole('button', { name: '시스템 설정 열기' }).click();
  await dialog.getByRole('button', { name: '다시 확인' }).click();
  await expect(dialog.getByText('설치됨', { exact: true })).toHaveCount(2);
  expect(attempts).toEqual([['browser', 'desktop'], ['desktop']]);
});

test('the VM uses a separate download, guest approval and reversible activation', async ({
  page,
  server,
}) => {
  let phase = '',
    enabled = false;
  const actions: string[] = [];
  await page.route('**/v1/ui/session', async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), desktopTheme: 'system' } });
  });
  await page.route('**/v1/ui/extensions', async (route) => {
    const { action, names, step, key } = route.request().postDataJSON();
    if (action === 'install') {
      expect(names).toEqual(['desktop', 'macos-vm']);
      actions.push(action);
      phase = 'installed';
    }
    if (action === 'vm') {
      actions.push(step);
      if (step === 'create') phase = 'stopped';
      if (step === 'open') phase = 'needs_setup';
      if (step === 'approve') {
        expect(key).toBe('a'.repeat(64));
        phase = 'running';
      }
      if (step === 'stop') phase = 'ready';
      if (step === 'enable' || step === 'disable') enabled = step === 'enable';
    }
    const state = phase ? 'installed' : 'missing';
    await route.fulfill({
      json: {
        ...catalog('installed', state, state),
        offer: action === 'welcome',
        vm: phase ? { phase, enabled } : undefined,
      },
    });
  });
  await page.setViewportSize({ width: 375, height: 740 });
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await connectBrowser(page, server);
  const dialog = page.getByRole('dialog');
  const button = (name: string) => dialog.getByRole('button', { name, exact: true });
  const option = dialog.getByRole('checkbox', { name: /macOS VM/ });
  const parent = dialog.getByRole('checkbox', { name: 'Agent Desktop' });
  await option.focus();
  await page.keyboard.press('Space');
  await expect(parent).toBeChecked();
  await option.uncheck();
  await expect(parent).not.toBeChecked();
  await option.check();
  await button('선택 항목 설치').click();
  await expect(button('macOS 다운로드 및 템플릿 생성')).toBeVisible();
  expect(actions).toEqual(['install']);
  await expect(dialog.getByRole('checkbox')).toHaveCount(0);
  await button('macOS 다운로드 및 템플릿 생성').click();
  await button('템플릿 창 열기').click();
  await expect(dialog.getByText(/meca-setup.sh/)).toBeVisible();
  const submit = button('게스트 키 확인 및 승인');
  await expect(submit).toBeDisabled();
  await dialog.getByLabel(/VM에 표시된 공개 키/).fill('a'.repeat(64));
  await submit.click();
  await button('템플릿 종료').click();
  await expect(button('새 작업에 사용')).toBeVisible();
  expect(enabled).toBe(false);
  await button('새 작업에 사용').click();
  await button('새 작업에서 사용 중지').click();
  await expect(button('새 작업에 사용')).toBeVisible();
  expect(actions).toEqual(['install', 'create', 'open', 'approve', 'stop', 'enable', 'disable']);
});
