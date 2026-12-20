// Purpose: Assemble the versioned Astryx diffs into Bun's single package patch.
// Pattern: Build input generation.
// Usage: bun run deps prepares the patch before the frozen install.
// Related: webui/package.json, docs/webui-patches.md.
import { readFile, rename, rm } from 'node:fs/promises';
import { join } from 'node:path';

const { dependencies, patchedDependencies } = await Bun.file('package.json').json();

const version = dependencies['@astryxdesign/core'];
const patches: Record<string, string> = patchedDependencies;
const output = patches[`@astryxdesign/core@${version}`];
if (!output) throw new Error(`Missing Astryx Core patch for ${version}`);

const directory = join('patches', `astryx-${version}`);
const parts = ['chat-scroll', 'markdown-render', 'markdown-parser', 'streaming-text'];
const contents = await Promise.all(
  parts.map(async (part) => {
    const path = join(directory, `${part}.patch`);
    const diff = await readFile(path, 'utf8');
    if (!diff.startsWith('diff --git ') || !diff.endsWith('\n')) {
      throw new Error(`Incomplete Astryx patch: ${path}`);
    }
    return diff;
  })
);
const temporary = `${output}.${process.pid}.tmp`;
try {
  await Bun.write(temporary, contents.join(''));
  await rename(temporary, output);
} finally {
  await rm(temporary, { force: true });
}
