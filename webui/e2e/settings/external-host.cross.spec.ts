// Purpose: Verify external model settings use app references and keep credentials out of requests.
// Pattern: Embedded browser acceptance against authenticated host registration and native commands.
// Usage: bun run test:e2e --project=chromium settings/external-host.cross.spec.ts.
// Related: cmd/meca/ui_browser_test.go, webui/src/pages/workspace/ui/settings/model-form.tsx.
import { readFile } from 'node:fs/promises';
import { expect } from '@playwright/test';
import { connectBrowser, test } from '#e2e/fixture';

test.use({ externalHost: true });

test('external model references save through the existing settings screen', {
  tag: '@external-host',
}, async ({ page, server }) => {
  const token = (await readFile(server.tokenFile, 'utf8')).trim();
  const registration = {
    protocol: 'meca.host.v2',
    app: 'browser-app',
    version: 'v1',
    models: [
      {
        ref: 'chat',
        source: 'synthetic',
        info: { id: 'browser-model', context_window: 32768 },
        tools: true,
      },
    ],
  };
  const registered = await page.request.post(`${server.url}/v1/host`, {
    headers: { Authorization: `Bearer ${token}` },
    data: { registrationJson: Buffer.from(JSON.stringify(registration)).toString('base64') },
  });
  expect(registered.ok()).toBe(true);
  await connectBrowser(page, server);
  await page.getByRole('button', { name: '설정', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  await dialog.getByRole('radio', { name: '외부 앱', exact: true }).check();
  await expect(dialog.getByRole('textbox', { name: /^Base URL/ })).toHaveCount(0);
  await expect(dialog.getByRole('textbox', { name: /API Key/ })).toHaveCount(0);
  await dialog.getByRole('textbox', { name: /앱 ID/ }).fill('browser-app');
  await dialog.getByRole('textbox', { name: /모델 참조/ }).fill('chat');
  await dialog.getByRole('textbox', { name: /카탈로그 버전/ }).fill('v1');
  await dialog.getByRole('combobox', { name: /모델 ID/ }).click();
  await page.getByRole('option', { name: 'browser-model', exact: true }).click();
  const saved = page.waitForRequest(
    (request) => request.url().endsWith('/v1/command') && !!request.postDataJSON()?.setModel
  );
  await dialog.getByRole('button', { name: '저장', exact: true }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: '네', exact: true }).click();
  const body = (await saved).postDataJSON().setModel;
  expect(body.external).toEqual({ app: 'browser-app', ref: 'chat', version: 'v1' });
  expect(body.provider).toBeUndefined();
  expect(body.endpoint).toBeUndefined();
  expect(body.credential).toBeUndefined();
  await expect(dialog).toBeHidden();
  await page.getByRole('button', { name: '설정', exact: true }).click();
  await expect(dialog.getByRole('textbox', { name: /앱 ID/ })).toHaveValue('browser-app');
});
