// Purpose: Verify provider discovery, saved selection and streamed Markdown without an external model.
// Pattern: Browser acceptance against the isolated local provider fixture.
// Usage: bun run test:e2e --project=chromium settings/model-selection.cross.spec.ts.
// Related: cmd/meca/ui_provider_test.go, cmd/meca/ui_markdown_provider_test.go.
import { expect } from '@playwright/test';
import { connectBrowser, create, send, test } from '#e2e/fixture';

for (const method of ['pointer', 'keyboard'] as const) {
  test(`a model selected with ${method} can be saved and render streamed Markdown`, async ({
    page,
    server,
  }) => {
    await connectBrowser(page, server);
    await create(page);
    await page.getByRole('button', { name: '설정', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: '설정', exact: true });
    await dialog.getByRole('textbox', { name: /^Base URL/ }).fill(server.provider);
    const model = dialog.getByRole('combobox', { name: /^모델 ID/ });
    await model.fill('selected-fixture');
    const option = page.getByRole('option', { name: 'selected-fixture-model', exact: true });
    // Focus first shows bootstrap choices; Enter waits for this query's own results.
    await expect(page.getByRole('option')).toHaveCount(1);
    if (method === 'pointer') await option.click();
    else {
      await expect(option).toBeVisible();
      await model.press('ArrowDown');
      await model.press('Enter');
    }
    await dialog.getByRole('button', { name: '저장', exact: true }).click();
    await expect(page.getByRole('alertdialog')).toBeVisible();
    const saving = page.waitForRequest(
      (request) => request.url().endsWith('/v1/command') && !!request.postDataJSON()?.setModel
    );
    await page.getByRole('alertdialog').getByRole('button', { name: '네', exact: true }).click();
    const selection = (await saving).postDataJSON().setModel;
    expect(selection.model).toBe('selected-fixture-model');
    expect(selection.endpoint).toBe(server.provider);
    await expect(dialog).toBeHidden();
    await page.getByRole('button', { name: '설정', exact: true }).click();
    const selected = dialog.getByRole('button', { name: /^모델 ID.*selected-fixture-model$/ });
    await expect(selected).toBeVisible();
    await selected.click();
    await model.fill('');
    await dialog.getByRole('button', { name: '저장', exact: true }).click();
    await expect(model).toHaveAttribute('aria-invalid', 'true');
    await model.fill('manual-fixture-model');
    await dialog.getByRole('textbox', { name: /^Base URL/ }).click();
    await dialog.getByRole('button', { name: '저장', exact: true }).click();
    await expect(page.getByRole('alertdialog')).toBeVisible();
    await page
      .getByRole('alertdialog')
      .getByRole('button', { name: '아니오', exact: true })
      .click();
    await expect(page.getByRole('alertdialog')).toHaveCount(0);
    await dialog.getByRole('button', { name: '닫기', exact: true }).click();
    await page
      .getByRole('alertdialog')
      .getByRole('button', { name: '변경 버리기', exact: true })
      .click();
    await expect(dialog).toBeHidden();

    await send(page, 'MARKDOWN_SELECTION_FIXTURE');
    const history = page.locator(
      '[data-testid="history-rows"] [data-testid="response-content"] > .astryx-markdown'
    );
    await expect(
      history.getByRole('heading', { name: 'Model selection integration', exact: true })
    ).toBeVisible();
    await expect(history.getByRole('listitem')).toHaveText(['first', 'second']);
    await expect(history.getByRole('cell', { name: 'selection', exact: true })).toBeVisible();
    await expect(history.getByText('MECA integration', { exact: true })).toBeVisible();
  });
}

test('invalid provider addresses return focus to the field and explain the error', async ({
  page,
  server: fixture,
}) => {
  await connectBrowser(page, fixture);
  await create(page);
  await page.getByRole('button', { name: '설정', exact: true }).click();
  const endpoint = page.getByRole('textbox', { name: /Base URL/ });
  await endpoint.fill('https://');
  await page.getByRole('button', { name: '연결 진단', exact: true }).click();
  await expect(endpoint).toBeFocused();
  await expect(endpoint).toHaveAttribute('aria-invalid', 'true');
  await expect(
    page.getByText('올바른 HTTP 또는 HTTPS 서버 주소를 입력해 주세요.', { exact: true })
  ).toBeVisible();
});

test('OpenRouter routing survives model selection and reopening settings', async ({
  page,
  server,
}) => {
  await connectBrowser(page, server);
  const settings = page.getByRole('button', { name: '설정', exact: true });
  await settings.click();
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  await dialog.getByRole('radio', { name: 'OpenRouter', exact: true }).check();
  await expect(dialog.getByText(/OPENROUTER_API_KEY/)).toBeVisible();
  await expect(dialog.getByLabel('API Key', { exact: true })).toHaveValue('');
  await dialog.getByRole('textbox', { name: /^Base URL/ }).fill(server.provider);
  await expect(dialog.getByText(/OPENROUTER_API_KEY/)).toHaveCount(0);
  await dialog.getByLabel('API Key', { exact: true }).fill('local-fixture');
  const standard = dialog.getByRole('radio', { name: /균형/ });
  await standard.press('ArrowRight');
  await expect(dialog.getByRole('radio', { name: /Nitro/ })).toBeChecked();
  await page.keyboard.press('ArrowRight');
  const input = dialog.getByRole('combobox', { name: /^모델 ID/ });
  await input.focus();
  await expect(page.getByRole('option')).toHaveCount(1);
  await input.fill('example UNLISTED');
  await expect(page.getByRole('option')).toHaveText(/^fixture-model/);
  await input.clear();
  await expect(page.getByRole('option')).toContainText('selected-fixture-model');
  await input.fill('fixture SELECTED');
  const choice = page.getByRole('option', { name: /selected-fixture-model/ });
  await expect(choice).toContainText('입력 $0.25 · 출력 $2 / 1M');
  await choice.click();
  await dialog.getByRole('button', { name: '저장', exact: true }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: '네', exact: true }).click();
  await expect(dialog).toBeHidden();
  await settings.click();
  await expect(dialog.getByRole('radio', { name: /Floor/ })).toBeChecked();
  await expect(
    dialog.getByRole('button', { name: /^모델 ID.*selected-fixture-model$/ })
  ).toBeVisible();
});

test('OpenAI selection and effort persist and usage is attributed to the saved model', async ({
  page,
  server,
}) => {
  await connectBrowser(page, server);
  const settings = page.getByRole('button', { name: '설정', exact: true });
  const dialog = page.getByRole('dialog', { name: '설정', exact: true });
  await settings.click();
  await dialog.getByRole('radio', { name: 'OpenAI', exact: true }).check();
  await dialog.getByRole('textbox', { name: /^Base URL/ }).fill(`${server.provider}/openai/v1`);
  await dialog.getByLabel('API Key', { exact: true }).fill('local-fixture');
  await dialog.getByRole('combobox', { name: /^모델 ID/ }).fill('gpt-6.1');
  await page.getByRole('option', { name: 'gpt-6.1-terra', exact: true }).click();
  const effort = dialog.getByRole('combobox', { name: /추론 강도/ });
  await effort.click();
  await page.getByRole('option', { name: 'max', exact: true }).click();
  await dialog.getByRole('button', { name: '저장', exact: true }).click();
  await page.getByRole('alertdialog').getByRole('button', { name: '네', exact: true }).click();
  await expect(dialog).toBeHidden();
  await settings.click();
  await expect(effort).toContainText('max');
  await dialog.getByRole('button', { name: '닫기', exact: true }).click();
  await create(page);
  await send(page, 'Report token usage');
  await expect(page.getByTestId('execution-status')).toContainText('≈$');
  await send(page, '!usage');
  await expect(page.getByRole('tab', { name: '사용량', exact: true })).toHaveAttribute(
    'aria-selected',
    'true'
  );
  const report = page.getByTestId('usage-report');
  await expect(report.getByText('openai · gpt-6.1-terra', { exact: true })).toBeVisible();
  await report.getByRole('radio', { name: '현재 대화' }).click();
  await expect(report.getByText('openai · gpt-6.1-terra', { exact: true })).toBeVisible();
});
