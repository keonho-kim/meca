// Purpose: Reject success when a selected browser smoke check never ran.
// Pattern: Playwright result gate.
// Usage: The browser configuration registers this reporter alongside line output.
// Related: webui/playwright.config.ts, webui/package.json, .github/workflows/release.yml.
import { rm, rmdir } from 'node:fs/promises';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { FullConfig, FullResult, Reporter, Suite, TestCase } from '@playwright/test/reporter';

export default class RequiredChecks implements Reporter {
  private smoke: TestCase[] = [];
  private output?: string;

  onBegin(config: FullConfig, suite: Suite) {
    const directory = fileURLToPath(new URL('../test-results', import.meta.url));
    if (config.projects[0]?.outputDir === directory) this.output = directory;
    this.smoke = suite.allTests().filter((test) => test.tags.includes('@smoke'));
  }

  async onEnd(result: FullResult) {
    if (result.status !== 'passed' || process.argv.includes('--list')) {
      this.output = undefined;
      return;
    }
    const missing = this.smoke.filter((test) => test.outcome() === 'skipped');
    if (!missing.length) return;
    for (const test of missing) console.error(`Required browser check did not run: ${test.title}`);
    this.output = undefined;
    return { status: 'failed' as const };
  }

  async onExit() {
    // Leave failure reports and explicit output locations to the caller.
    if (
      !this.output ||
      process.env.PLAYWRIGHT_LAST_RUN_OUTPUT_FILE ||
      process.argv.some((arg) => arg.startsWith('--last-failed-file'))
    )
      return;
    await rm(join(this.output, '.last-run.json'), { force: true });
    await rmdir(this.output).catch((error: NodeJS.ErrnoException) => {
      if (error.code !== 'ENOTEMPTY' && error.code !== 'ENOENT') throw error;
    });
  }
}
