// Purpose: Keep replayed control frames from reversing query-cache task state after completion.
// Pattern: Deterministic event-observer boundary regression.
// Usage: bun test src/pages/workspace/api/events-replay.test.ts.
// Related: webui/src/pages/workspace/api/events.ts, webui/src/pages/workspace/model/history-handoff.ts.
import { expect, test } from 'bun:test';
import { settleStream } from '#test/event-stream';
import { observerFixture } from '#test/observer';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { awaitSubmission } from '@/pages/workspace/model/submission';
import type { EventJson, SnapshotJson } from '@/shared/api';
import { queries } from '@/shared/api';

test('duplicate and old-epoch controls cannot overwrite a completed task in the query cache', async () => {
  const fixture = observerFixture();
  try {
    const source = await fixture.start();
    const emit = (event: EventJson) =>
      source.dispatchEvent(new MessageEvent('event', { data: JSON.stringify({ event }) }));
    const identity = { workspaceId: 'w', sessionId: 's', taskId: 't' };
    emit({ ...identity, kind: 'request_finished', cursor: 'epoch:3', status: 'answered' });
    for (const cursor of ['epoch:2', 'epoch:3', 'old:99']) {
      emit({ ...identity, kind: 'request_started', cursor, status: 'running' });
      expect(queries.getQueryData<SnapshotJson>(['state', 'w', 's'])?.task?.status).toBe(
        'answered'
      );
    }
    expect(useWorkspaceStore.getState().tasks.t?.status).toBe('answered');
  } finally {
    fixture.restore();
  }
});

test('stale completions cannot start queued work or invalidate freshly loaded history', async () => {
  const fixture = observerFixture();
  const { target } = fixture;
  const history = ['history', 'w', 's', '0'];
  const starts: string[] = [];
  let started!: () => void;
  const submission = new Promise<void>((resolve) => {
    started = resolve;
  });
  try {
    const source = await fixture.start(async (_url, options) => {
      const command = JSON.parse(String(options?.body));
      if (command.state)
        return Response.json({
          state: {
            cursor: 'epoch:10',
            workspaceId: 'w',
            tasks: [{ id: 't', sessionId: 's', status: 'running' }],
          },
        });
      if (command.start) {
        starts.push(command.start.text);
        started();
        return Response.json({ task: { id: 'next', status: 'running' } });
      }
      throw new Error('Unexpected replay fixture command');
    });
    useWorkspaceStore.getState().enqueue(target, {
      text: 'queued once',
      paths: [],
      files: [],
      revision: 0,
    });
    const emit = (cursor: string) =>
      source.dispatchEvent(
        new MessageEvent('event', {
          data: JSON.stringify({
            event: {
              workspaceId: 'w',
              sessionId: 's',
              taskId: 't',
              kind: 'request_finished',
              cursor,
              status: 'answered',
              outcome: { status: 'completed' },
            },
          }),
        })
      );
    queries.setQueryData(history, { items: [] });
    for (const cursor of ['epoch:9', 'epoch:10', 'old:99']) emit(cursor);
    await settleStream();
    expect(starts).toEqual([]);
    expect(useWorkspaceStore.getState().tasks.t?.status).toBe('running');
    expect(queries.getQueryState(history)?.isInvalidated).toBe(false);

    emit('epoch:11');
    await submission;
    await awaitSubmission(target);
    expect(starts).toEqual(['queued once']);
    queries.setQueryData(history, { items: ['fresh'] });
    emit('epoch:11');
    emit('old:100');
    await settleStream();
    expect(starts).toEqual(['queued once']);
    expect(queries.getQueryState(history)?.isInvalidated).toBe(false);
  } finally {
    fixture.restore();
  }
});
