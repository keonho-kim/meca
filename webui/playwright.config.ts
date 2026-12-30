// Purpose: Run browser behavior tests against isolated embedded MECA servers.
// Pattern: Browser test configuration.
// Usage: bun run test:e2e --project=chromium after building the embedded UI.
// Related: webui/e2e/prepare.ts, webui/e2e/required.ts, cmd/meca/ui_browser_test.go.
import { defineConfig } from '@playwright/test';

const portable = '**/*.cross.spec.ts';

export default defineConfig({
  testDir: 'e2e',
  globalSetup: './e2e/prepare.ts',
  preserveOutput: 'failures-only',
  forbidOnly: true,
  workers: 1,
  timeout: 60000,
  // Cold native workers and parallel browser engines on hosted runners can
  // take longer than the default five seconds. Wait on actual UI state.
  expect: { timeout: process.env.CI ? 20000 : 5000 },
  reporter: [['line'], ['./e2e/required.ts']],
  projects: [
    { name: 'chromium', use: { browserName: 'chromium' } },
    { name: 'firefox', use: { browserName: 'firefox' }, testMatch: portable },
    { name: 'webkit', use: { browserName: 'webkit' }, testMatch: portable },
  ],
  use: {
    ignoreHTTPSErrors: process.env.MECA_UI_TLS === '1',
    locale: 'ko-KR',
    viewport: { width: 1440, height: 1000 },
    trace: 'off',
    screenshot: 'only-on-failure',
  },
});
