// Purpose: Verify request preflight accounts for UTF-8 and JSON escaping before uploads.
// Pattern: Pure boundary contract tests.
// Usage: bun test src/pages/workspace/model/submission-limits.test.ts.
// Related: webui/src/pages/workspace/model/composer/submission-limits.ts.
import { expect, test } from 'bun:test';
import { admitSubmission } from '@/pages/workspace/model/composer/submission-limits';
import { emptyInput } from '@/pages/workspace/model/types';
import { failure } from '@/shared/lib/errors';

const limits = { promptBytes: '1500', commandBytes: '2000' };
test('submission checks the UTF-8 prompt and escaped request before uploading', async () => {
  for (const text of ['한'.repeat(500), 'x'.repeat(1000)]) {
    await admitSubmission({ ...emptyInput(), text }, limits);
  }
  for (const text of ['😀'.repeat(376), '"'.repeat(1000)]) {
    const error = await admitSubmission({ ...emptyInput(), text }, limits).catch(
      (error: unknown) => error
    );
    expect(error).toEqual(failure('input_limit'));
  }
});
