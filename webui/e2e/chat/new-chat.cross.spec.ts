// Purpose: Verify draft handling during workspace selection and conversation creation.
// Pattern: Browser behavior regression against the isolated server.
// Usage: Run through the Playwright browser suite.
// Related: webui/src/pages/workspace/ui/workspace-page.tsx.
import { expect } from '@playwright/test';
import {
  chooseMode,
  connectBrowser,
  create,
  input,
  rpc,
  send,
  test,
  workspaceButton,
} from '#e2e/fixture';

test('workspace selection enables the same empty chat without a new-chat click', async ({
  server: fixture,
  page,
}) => {
  await page.route('**/v1/command', async (route) => {
    if (!route.request().postDataJSON().listWorkspaces) return route.continue();
    const response = await route.fetch({
      headers: { ...route.request().headers(), accept: 'application/json' },
    });
    const reply = await response.json();
    delete reply.workspaces.defaultId;
    await route.fulfill({ response, json: reply });
  });
  await connectBrowser(page, fixture);
  await expect(input(page)).toHaveAttribute('contenteditable', 'false');
  await expect(page.getByRole('heading', { name: '어떤 작업을 시작할까요?' })).toBeVisible();
  await expect(page.getByRole('button', { name: '대화 검색', exact: true })).toHaveCount(0);
  await workspaceButton(page, 'alpha').click();
  await expect(input(page)).toHaveAttribute('contenteditable', 'true');
  // Only the initial workspace list needs the missing default.
  await page.unroute('**/v1/command');
  await expect(page.getByRole('heading', { name: '어떤 작업을 시작할까요?' })).toBeVisible();
  await page.locator('input[type=file]').setInputFiles({
    name: 'first-image.png',
    mimeType: 'image/png',
    buffer: Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGMQMgn7DwAClAGcHVtGXwAAAABJRU5ErkJggg==',
      'base64'
    ),
  });
  await expect(page.getByRole('region', { name: '첨부 이미지', exact: true })).toBeVisible();
  await send(page, 'First request without creating a conversation');
  await expect(page).toHaveURL(/\/c\/session_/);
  await expect(input(page)).toHaveText('');
  await expect(page.getByRole('region', { name: '첨부 이미지', exact: true })).toHaveCount(0);
  await expect(page.getByRole('button', { name: '대화 검색', exact: true })).toBeVisible();
  await create(page);
  await expect(page.getByRole('heading', { name: '어떤 작업을 시작할까요?' })).toBeVisible();
  await expect(page.getByRole('button', { name: '대화 검색', exact: true })).toHaveCount(0);
});

test('a rejected creation keeps the draft and retry submits it once', async ({
  page,
  server: fixture,
}) => {
  await connectBrowser(page, fixture);
  await workspaceButton(page, 'alpha').click();
  let creations = 0;
  let starts = 0;
  await page.route('**/v1/command', async (route) => {
    const command = route.request().postDataJSON();
    if (command.start) starts++;
    if (command.selectSession?.create && ++creations === 1)
      return route.fulfill({ status: 503, json: { error: { code: 'unavailable' } } });
    await route.continue();
  });
  await send(page, 'Preserve this draft');
  await expect(input(page)).toHaveAttribute('contenteditable', 'true');
  await expect(input(page)).toHaveText('Preserve this draft');
  expect(starts).toBe(0);
  await page.getByRole('button', { name: /^(전송|보내기)$/ }).click();
  await expect(page).toHaveURL(/\/c\/session_/);
  await expect(input(page)).toHaveText('');
  expect(creations).toBe(2);
  expect(starts).toBe(1);
});

test('creation does not redirect or submit after switching workspaces', async ({
  page,
  server: fixture,
}) => {
  await connectBrowser(page, fixture);
  const { workspaces } = await rpc(page, { listWorkspaces: {} });
  const beta = workspaces?.items?.find((workspace) => workspace.name === 'beta');
  if (!beta?.id) throw new Error('The fixture did not register the beta workspace');
  const destination = new URL(`/ui/w/${beta.id}`, fixture.url).href;
  await workspaceButton(page, 'alpha').click();
  let release = () => {};
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  let arrived = () => {};
  const ready = new Promise<void>((resolve) => {
    arrived = resolve;
  });
  let finished = () => {};
  const settled = new Promise<void>((resolve) => {
    finished = resolve;
  });
  let starts = 0;
  await page.route('**/v1/command', async (route) => {
    const command = route.request().postDataJSON();
    if (command.start) starts++;
    if (!command.selectSession?.create) return route.continue();
    const response = await route.fetch();
    arrived();
    await held;
    await route.fulfill({ response });
    finished();
  });
  try {
    await send(page, 'Keep alpha draft after navigation');
    await ready;
    // The new session can move the next workspace while the create reply is held.
    await workspaceButton(page, 'beta').press('Enter');
    await expect(page).toHaveURL(destination);
    release();
    await settled;
    await expect(input(page)).toHaveAttribute('contenteditable', 'true');
    await expect(page).toHaveURL(destination);
    await workspaceButton(page, 'alpha').click();
    await expect(input(page)).toHaveText('Keep alpha draft after navigation');
    expect(starts).toBe(0);
  } finally {
    release();
  }
});

test('execution settings save a mode for the first request without losing the draft', async ({
  server,
  page,
}) => {
  await connectBrowser(page, server);
  await workspaceButton(page, 'alpha').click();
  await input(page).fill('First request');
  await page.getByRole('button', { name: '설정', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  await dialog.getByRole('button', { name: '실행', exact: true }).click();
  const team = dialog.getByRole('radio', { name: 'Team', exact: true });
  await team.click();
  await expect(team).toBeChecked();
  await expect(page).toHaveURL(/\/w\/[^/]+$/);
  await dialog.getByRole('button', { name: '저장', exact: true }).click();
  await expect(dialog.getByTestId('execution-status')).toContainText('Team');
  await dialog.getByRole('button', { name: '닫기', exact: true }).click();
  await expect(input(page)).toHaveText('First request');
  await page.reload();
  await expect(page.getByTestId('execution-status')).toContainText('Team');
});

test('config only edits concurrency with Swarm enabled and saves the execution page', async ({
  server,
  page,
}) => {
  await connectBrowser(page, server);
  await create(page);
  await send(page, '!config');
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  const field = dialog.getByLabel('Swarm 동시 실행 세션 수', { exact: true });
  await expect(field).toBeDisabled();
  await dialog.getByRole('radio', { name: 'Swarm', exact: true }).click();
  await expect(field).toBeEnabled();
  await expect(field).toHaveValue('4');
  await dialog.getByRole('button', { name: '동시 실행 수 줄이기' }).click();
  await expect(field).toHaveValue('3');
  await dialog.getByRole('button', { name: '동시 실행 수 늘리기' }).click();
  await field.press('ArrowUp');
  await expect(field).toHaveValue('5');
  await dialog.getByRole('button', { name: '저장', exact: true }).click();
  await expect.poll(async () => (await rpc(page, { state: {} })).state?.swarmConcurrency).toBe(5);
  await page.reload();
  await send(page, '!config');
  await expect(field).toHaveValue('5');
  await field.fill('16');
  await dialog.getByRole('button', { name: '저장', exact: true }).click();
  await expect.poll(async () => (await rpc(page, { state: {} })).state?.swarmConcurrency).toBe(16);
  await dialog.getByRole('radio', { name: 'Single', exact: true }).click();
  await expect(field).toBeDisabled();
  await dialog.getByRole('button', { name: '저장', exact: true }).click();
  await expect.poll(async () => !!(await rpc(page, { state: {} })).state?.swarm).toBe(false);
});

test('mode command and selection prepare a conversation and preserve draft ownership', async ({
  server: fixture,
  page,
}) => {
  await connectBrowser(page, fixture);
  await workspaceButton(page, 'alpha').click();
  await chooseMode(page, 'Team');
  await expect(page).toHaveURL(/\/c\/session_/);
  await expect(input(page)).toHaveText('');
  await workspaceButton(page, 'beta').click();
  await expect(page).toHaveURL(/\/w\/[^/]+$/);
  await expect(page.getByTestId('execution-status')).toContainText('Single');
  await input(page).fill('Team draft');
  await openModeFromPalette(page);
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  await dialog.getByRole('button', { name: '닫기', exact: true }).click();
  await expect(input(page)).toHaveText('Team draft');
  await expect(page.getByRole('button', { name: '대화 검색', exact: true })).toHaveCount(0);
});

test('unsaved files prevent session creation without moving the draft', async ({
  page,
  server: fixture,
}) => {
  await connectBrowser(page, fixture);
  await workspaceButton(page, 'alpha').click();
  await input(page).fill('Draft beside an edited file');
  await page.getByRole('tab', { name: '파일', exact: true }).click();
  await page.getByRole('button', { name: 'sample.go', exact: true }).click();
  const editor = page.getByRole('textbox', { name: /sample\.go$/ });
  await editor.fill('package changed');
  await expect(editor).toHaveValue('package changed');
  let creations = 0;
  await page.route('**/v1/command', async (route) => {
    if (route.request().postDataJSON().selectSession?.create) creations++;
    await route.continue();
  });
  await openModeFromPalette(page);
  await expect(
    page.getByText('작성 중인 내용을 저장하거나 버린 뒤 이동해 주세요.', { exact: true })
  ).toBeVisible();
  expect(creations).toBe(0);
  await expect(input(page)).toHaveText('Draft beside an edited file');
  await expect(editor).toHaveValue('package changed');
});

async function openModeFromPalette(page: import('@playwright/test').Page) {
  await input(page).press('Control+k');
  const palette = page.getByRole('dialog', { name: '명령 및 스킬' });
  await palette.getByRole('combobox').fill('!mode');
  await palette
    .getByRole('option')
    .filter({ hasText: /!mode(?!l)/ })
    .click();
}
