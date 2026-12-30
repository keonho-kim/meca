// Purpose: Verify eight persisted locales, draft preservation and atomic translation loading.
// Pattern: Browser language contracts against the isolated server.
// Usage: Run in Chromium, Firefox and WebKit with the portable suite.
// Related: webui/src/shared/i18n/, webui/src/pages/workspace/ui/navigation/language-menu.tsx.
import { expect } from '@playwright/test';
import { connectBrowser, openChat, rpc, send, test } from '#e2e/fixture';

const choices = [
  ['en', 'en', 'English', 'Language', 'Settings'],
  ['ko', 'ko-KR', '한국어', '언어', '설정'],
  ['zh-CN', 'zh-CN', '简体中文', '语言', '设置'],
  ['ja', 'ja-JP', '日本語', '言語', '設定'],
  ['fr', 'fr-FR', 'Français', 'Langue', 'Paramètres'],
  ['de', 'de-DE', 'Deutsch', 'Sprache', 'Einstellungen'],
  ['es', 'es-ES', 'Español', 'Idioma', 'Ajustes'],
  ['pt-BR', 'pt-BR', 'Português (Brasil)', 'Idioma', 'Configurações'],
] as const;

test('eight languages preserve drafts and the editor while switching and reopening', async ({
  page,
  context,
  server,
}) => {
  const languagesRequested: string[] = [];
  page.on('request', (request) => {
    if (/\/ui\/assets\/(zh-CN|ja|fr|de|es|pt-BR)-/.test(request.url()))
      languagesRequested.push(request.url());
  });
  await openChat(page, server);
  expect(languagesRequested).toEqual([]);
  const request = 'THINKING_FIXTURE language switching';
  await send(page, request);
  await expect(page.locator('[data-testid="live-output"] [data-testid="thinking"]')).toContainText(
    'Inspect'
  );
  const draft = page.locator('[data-testid="composer"]').getByRole('combobox');
  const literal = 'Keep 中文・日本語・한글・français・Português 🌏';
  await draft.fill(literal);
  await page.getByRole('tab', { name: '파일', exact: true }).click();
  await page.getByRole('button', { name: 'sample.go', exact: true }).click();
  const editor = page.getByRole('textbox', { name: /sample\.go$/ });
  const source = 'package sample\n\nvar Draft = "保持・保持する・preservar"\n';
  await editor.fill(source);
  const original = await editor.elementHandle();
  let language = '언어';
  try {
    for (const [preference, locale, option, menu, settings] of choices) {
      await page.getByRole('button', { name: language, exact: true }).click();
      const item = page.getByRole('menuitem', { name: option, exact: true });
      await expect(item).toHaveAttribute('lang', locale);
      await item.click();
      await expect(page.locator('html')).toHaveAttribute('lang', locale);
      await expect(page.locator('html')).toHaveAttribute('dir', 'ltr');
      await expect(page.getByRole('button', { name: settings, exact: true })).toBeVisible();
      expect((await rpc(page, { state: {} })).state?.language).toBe(preference);
      await expect(draft).toHaveText(literal);
      await expect(editor).toHaveValue(source);
      expect(await editor.evaluate((element, first) => element === first, original)).toBe(true);
      await expect(editor).toBeVisible();
      language = menu;
    }
    expect(languagesRequested.length).toBeGreaterThan(0);
    const peer = await context.newPage();
    try {
      await peer.goto(`${server.url}/ui/`);
      await expect(peer.locator('html')).toHaveAttribute('lang', 'pt-BR');
      await expect(peer.getByRole('tab', { name: 'Conversa', exact: true })).toBeVisible();
      await expect(editor).toHaveValue(source);
    } finally {
      await peer.close();
    }
    await page.request.post(`${server.provider}/test/release-thinking`);
    await expect
      .poll(async () => JSON.stringify((await rpc(page, { history: {} })).history))
      .toContain(`Completed: ${request}`);
    await expect(draft).toHaveText(literal);
    await expect(editor).toHaveValue(source);
  } finally {
    await original.dispose();
  }
});

test('automatic selection uses the first supported browser language', async ({ page, server }) => {
  await connectBrowser(page, server);
  await rpc(page, { setSettings: { language: 'auto' } });
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'languages', { value: ['ru-RU', 'ja-JP', 'en-US'] });
    Object.defineProperty(navigator, 'language', { value: 'ru-RU' });
  });
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('lang', 'ja-JP');
  await expect(page.getByRole('tab', { name: '会話', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: '設定', exact: true })).toBeVisible();
  expect((await rpc(page, { state: {} })).state?.language).toBe('auto');
});

test('a failed catalog leaves the language and draft intact and can be retried', async ({
  page,
  server,
}) => {
  await openChat(page, server);
  const draft = page.locator('[data-testid="composer"]').getByRole('combobox');
  await draft.fill('Do not lose this draft');
  await page.route('**/ui/assets/fr-*.js', (route) =>
    route.fulfill({ status: 503, body: 'Unavailable' })
  );
  await page.getByRole('button', { name: '언어', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Français', exact: true }).click();
  await expect(page.locator('.astryx-banner[data-status=error]')).toContainText(
    '선택한 언어를 불러오지 못했습니다'
  );
  await expect(page.locator('html')).toHaveAttribute('lang', 'ko-KR');
  expect((await rpc(page, { state: {} })).state?.language).toBe('ko');
  await expect(draft).toHaveText('Do not lose this draft');
  await page.unroute('**/ui/assets/fr-*.js');
  await page.getByRole('button', { name: '언어', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Français', exact: true }).click();
  await expect(page.locator('html')).toHaveAttribute('lang', 'fr-FR');
  await expect(page.locator('.astryx-banner[data-status=error]')).toHaveCount(0);
  await expect(draft).toHaveText('Do not lose this draft');
});

test('fixed commands follow locale changes and open the keyboard-accessible language menu', async ({
  page,
  server,
}) => {
  await openChat(page, server);
  const draft = page.locator('[data-testid="composer"]').getByRole('combobox');
  await rpc(page, { setSettings: { language: 'fr' } });
  await expect(page.locator('html')).toHaveAttribute('lang', 'fr-FR');
  await page.setViewportSize({ width: 390, height: 1000 });
  await draft.fill('!language');
  await expect(page.getByRole('option').filter({ hasText: '!language' })).toContainText(
    'Langue de l’interface'
  );
  await rpc(page, { setSettings: { language: 'ja' } });
  await expect(page.locator('html')).toHaveAttribute('lang', 'ja-JP');
  await expect(draft).toHaveText('!language');
  const option = page.getByRole('option').filter({ hasText: '!language' });
  await expect(option).toContainText('表示言語');
  await option.click();
  await expect(draft).toHaveText('!language');
  await page
    .locator('[data-testid="composer"]')
    .getByRole('button', { name: '送信', exact: true })
    .click();
  await expect(page.getByRole('menuitem', { name: '日本語', exact: true })).toHaveAttribute(
    'aria-current',
    'true'
  );
  const english = page.getByRole('menuitem', { name: 'English', exact: true });
  await english.focus();
  await english.press('Enter');
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  await page.getByRole('button', { name: 'Language', exact: true }).click();
  await expect(page.getByRole('menuitem', { name: 'English', exact: true })).toHaveAttribute(
    'aria-current',
    'true'
  );
  await page.keyboard.press('Escape');
  await expect(page.getByRole('menu')).toHaveCount(0);
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  await expect(page.getByRole('tab', { name: 'Conversation', exact: true })).toBeVisible();
});
