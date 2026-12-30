// Purpose: Open a native file editor and position its caret for browser edits.
// Pattern: Shared file workflow actions.
// Usage: Editor scenarios seed only the files needed by the current example.
// Related: webui/src/shared/ui/code-editor/index.tsx.
import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import type { Locator, Page } from '@playwright/test';
import { type BrowserFixture, connectBrowser, createInGroup } from '#e2e/fixture';
export const undo = 'ControlOrMeta+z';
export const redo = process.platform === 'win32' ? 'Control+y' : 'ControlOrMeta+Shift+z';
export const source = 'const answer = 42;\nconst result = answer';
export const large = '// bounded source line\n'.repeat(44000);

export async function prepareFiles(
  page: Page,
  server: BrowserFixture,
  files: Record<string, string> = {}
) {
  for (const [name, body] of Object.entries(files))
    await writeFile(join(server.projectA, name), body);
  await connectBrowser(page, server);
  await createInGroup(page);
  await page.getByRole('tab', { name: '파일', exact: true }).click();
}

export async function openEditor(page: Page, filename: string) {
  await page.getByRole('button', { name: filename, exact: true }).click();
  const input = page.getByRole('textbox', {
    name: new RegExp(`${filename.replaceAll('.', '\\.')}$`),
  });
  await input.waitFor({ state: 'visible' });
  return input;
}
export async function atEnd(input: Locator) {
  await input.focus();
  await input.evaluate((element) => {
    const textarea = element as HTMLTextAreaElement;
    textarea.setSelectionRange(textarea.value.length, textarea.value.length);
  });
}
