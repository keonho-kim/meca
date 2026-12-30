// Purpose: Verify stream-follow controls, chronological recovery and automatic tool effects in the browser.
// Pattern: Controlled native fixture and explicit snapshot rendering contracts.
// Usage: Run through the Playwright browser suite.
// Related: cmd/meca/ui_burst_provider_test.go, webui/src/pages/workspace/model/timeline/live-timeline.ts.

import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import {
  connectBrowser,
  input,
  openChat,
  required,
  rpc,
  send,
  test,
  transcriptViewport,
} from '#e2e/fixture';

const archiveTest = test.extend({ archive: true });

test('the jump button returns from earlier history to the latest streamed output', async ({
  server: fixture,
  page,
}) => {
  await openChat(page, fixture);
  await send(page, 'SCROLL_BURST_FIXTURE');
  await expect(page.locator('[data-testid="live-output"]')).toContainText('Burst ready.');
  const { scroller, gap, jump: button, scrollUpFromEnd } = transcriptViewport(page);
  await expect(button).toHaveAttribute('inert', '');
  await page.request.post(`${fixture.provider}/test/start-burst`);
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeHidden();
  await expect(page.locator('[data-testid="history-rows"]')).toContainText('Completed burst.');
  await expect(button).toHaveAttribute('inert', '');
  await scrollUpFromEnd(800);
  await expect(button).not.toHaveAttribute('inert');
  await button.getByRole('button').click();
  await expect(button).toHaveAttribute('inert', '');
  await expect.poll(gap).toBeLessThan(2);
  await scroller.evaluate((node) => {
    node.dispatchEvent(new WheelEvent('wheel', { deltaY: -800, bubbles: true }));
    node.dispatchEvent(new Event('scrollend'));
    node.scrollTop -= 800;
  });
  await expect(button).not.toHaveAttribute('inert');
});

test('steering interrupts a held response and keeps its draft in order after reload', async ({
  server: fixture,
  page,
}) => {
  await openChat(page, fixture);
  await send(page, 'HOLD_FIXTURE first');
  await expect(page.getByTestId('live-output')).toContainText('Fixture');
  await input(page).fill('Use the new direction');
  await input(page).press('Enter');
  const history = page.getByTestId('history-rows');
  const order =
    /HOLD_FIXTURE first.*Fixture.*중단됨.*Use the new direction.*Completed: Use the new direction/s;
  await expect(history).toContainText(order);
  await page.reload();
  await expect(history).toContainText(order);
  await expect(history.getByText('Use the new direction', { exact: true })).toHaveCount(1);
});

test('snapshot tool and skill entries stay between their neighboring generations', async ({
  server: fixture,
  page,
}) => {
  await openChat(page, fixture);
  await send(page, 'HOLD_FIXTURE ordered recovery');
  await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeVisible();
  let persisted = false;
  const position = (n: number) => `ordered.${String(n).padStart(20, '0')}`;
  await page.route('**/v1/command', async (route) => {
    const command = route.request().postDataJSON();
    if (persisted && command.history)
      return route.fulfill({
        json: {
          history: {
            through: '1',
            items: [
              {
                sequence: '1',
                presentation: position(2),
                event: {
                  kind: 'tool_succeeded',
                  runId: 'ordered',
                  agent: 'z',
                  presentation: position(2),
                  tool: {
                    executionId: 'ordered-call',
                    name: 'load_skill',
                    phase: 'TOOL_PHASE_SUCCEEDED',
                  },
                },
              },
            ],
          },
        },
      });
    if (!command.state?.sessionId) return route.continue();
    const response = await route.fetch({
      headers: { ...route.request().headers(), accept: 'application/json' },
    });
    const reply = await response.json();
    const snapshot = reply.state;
    const taskId = snapshot.task.id;
    const base = {
      taskId,
      workspaceId: command.workspaceId,
      sessionId: command.state.sessionId,
      agent: 'z',
      runId: 'ordered',
    };
    snapshot.drafts = [
      {
        taskId,
        agent: 'a',
        generation: '2',
        presentation: position(4),
        startSequence: '9',
        thinking: 'Later reasoning after skill.',
      },
      {
        taskId,
        agent: 'z',
        generation: '1',
        presentation: position(1),
        startSequence: '3',
        thinking: 'Earlier reasoning before skill.',
      },
    ];
    snapshot.activity = [
      {
        ...base,
        sequence: '7',
        presentation: position(3),
        kind: 'skill_loaded',
        notice: { code: 'SKILL_READ', skill: { name: 'ordered-skill' } },
      },
      {
        ...base,
        sequence: '5',
        presentation: position(2),
        kind: 'tool_started',
        tool: { executionId: 'ordered-call', name: 'load_skill', phase: 'TOOL_PHASE_RUNNING' },
      },
    ];
    await route.fulfill({ response, json: reply });
  });
  for (let count = 0; count < 2; count++) {
    persisted = count === 1;
    await page.reload();
    const output = page.locator('[data-testid="live-output"]');
    await expect(output).toContainText('Later reasoning after skill.');
    const text = (await output.textContent()) ?? '';
    expect(text.indexOf('Earlier reasoning')).toBeLessThan(text.indexOf('load_skill'));
    expect(text.indexOf('load_skill')).toBeLessThan(text.indexOf('ordered-skill'));
    expect(text.indexOf('ordered-skill')).toBeLessThan(text.indexOf('Later reasoning'));
  }
  await page.unroute('**/v1/command');
  await page.getByRole('button', { name: '작업 중지', exact: true }).click();
});

test('one submitted task writes the file without user interaction', async ({
  page,
  server: fixture,
}) => {
  const { promise: ready, resolve: release } = Promise.withResolvers<void>();
  let starts = 0;
  let discovery = 0;
  await page.route('**/v1/command', async (route) => {
    const operation = route.request().postDataJSON();
    if (operation.state?.sessionId) {
      discovery++;
      await ready;
    }
    if (operation.start) starts++;
    await route.continue();
  });
  try {
    await openChat(page, fixture);
    await expect.poll(() => discovery).toBe(1);
    await send(page, 'EFFECT_FIXTURE');
  } finally {
    release();
  }
  await expect(page.locator('[data-testid="history-rows"]')).toContainText(
    'Completed: EFFECT_FIXTURE'
  );
  await expect(page.getByRole('dialog')).toHaveCount(0);
  expect(await readFile(join(fixture.home, 'automatic-written.txt'), 'utf8')).toBe(
    'automatic fixture\n'
  );
  expect(starts).toBe(1);
});

archiveTest(
  'virtual history and rejected tools never release following during reasoning handoff',
  async ({ server: fixture, page }) => {
    const session = required(fixture.archiveSession);
    await connectBrowser(page, fixture);
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    const workspace = required((await rpc(page, { listWorkspaces: {} })).workspaces?.defaultId);
    await page.goto(`${fixture.url}/ui/w/${workspace}/c/${session}`);
    // Release deterministic gates; each new request still executes the real rejection and persistence paths.
    await page.request.post(`${fixture.provider}/test/start-tool`);
    await page.request.post(`${fixture.provider}/test/finish-tool`);
    const { gap, jump } = transcriptViewport(page);
    for (let attempt = 0; attempt < 3; attempt++) {
      const prompt = `TOOL_CYCLE_FIXTURE scroll-${test.info().project.name}-${attempt}`;
      const started = await rpc(
        page,
        {
          start: {
            sessionId: session,
            key: `scroll-ownership-${test.info().project.name}-${attempt}`,
            text: prompt,
          },
        },
        workspace
      );
      const id = required(started.task?.id);
      await expect
        .poll(
          async () =>
            (await rpc(page, { listTasks: { sessionId: session } }, workspace)).tasks?.items?.find(
              (task) => task.id === id
            )?.status
        )
        .toBe('answered');
      await expect(page.getByRole('button', { name: '작업 중지', exact: true })).toBeHidden();
      await expect(page.locator('[data-testid="live-output"]')).toHaveCount(0);
      await expect(page.locator('[data-testid="history-rows"]')).toContainText(prompt);
      await expect(page.locator('[data-testid="completion-summary"]').last()).toBeVisible();
      await expect.poll(gap).toBeLessThan(2);
      await expect(jump).toHaveAttribute('inert', '');
    }
  }
);
