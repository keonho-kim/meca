// Purpose: Verify idle observer and snapshot lifetimes preserve the multiplexed connection.
// Pattern: Deterministic transport lifecycle regression test.
// Usage: bun test src/pages/workspace/api/events.test.ts with a fake WebSocket and clock.
// Related: webui/src/pages/workspace/api/events.ts, internal/serverapi/eventstream/writer.go.
import { expect, test } from 'bun:test';
import { settleStream, streamClock, TestSocket } from '#test/event-stream';
import { observerFixture } from '#test/observer';
import { waitSelections } from '@/pages/workspace/model/reference-queue';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { awaitSubmission } from '@/pages/workspace/model/submission';
import { queries } from '@/shared/api';

test('an idle observer remains open without application updates', async () => {
  const clock = streamClock();
  const fixture = observerFixture();
  try {
    const source = await fixture.start(async () =>
      Response.json({ state: { cursor: 'epoch:0', workspaceId: 'w', tasks: [] } })
    );
    await settleStream();
    await clock.advance(120000);
    expect(source.closed).toBe(false);
    expect(TestSocket.all).toHaveLength(1);
    expect(useWorkspaceStore.getState().streamStatus).toBe('connected');
    fixture.close();
    expect(source.closed).toBe(true);
    expect(clock.pending.size).toBe(0);
  } finally {
    fixture.restore();
    clock.restore();
  }
});

test('reconnecting reconciles a queued predecessor already made terminal by an interrupted snapshot', async () => {
  const fixture = observerFixture('queued');
  const { target } = fixture;
  let started!: () => void;
  const ready = new Promise<void>((resolve) => {
    started = resolve;
  });
  const starts: string[] = [];

  try {
    const historyKey = ['history', target.workspace, target.session, '0'];
    queries.setQueryData(historyKey, { items: [] });
    const usageKey = ['session-usage', target.workspace, target.session];
    queries.setQueryData(usageKey, { input: '0', output: '0' });
    useWorkspaceStore.setState({
      queues: {},
      pausedQueues: {},
      tasks: { previous: { id: 'previous', ...target, status: 'answered' } },
    });
    useWorkspaceStore
      .getState()
      .enqueue(target, { text: 'captured', paths: [], files: [], revision: 0 });
    void fixture.start(async (_url: string | URL | Request, options?: RequestInit) => {
      const command = JSON.parse(String(options?.body));
      if (command.state)
        return Response.json({
          state: {
            workspaceId: 'w',
            cursor: 'epoch:1',
            task: { id: 'previous', sessionId: target.session, status: 'answered' },
          },
        });
      if (command.taskStatus)
        return Response.json({
          task: {
            id: 'previous',
            sessionId: target.session,
            status: 'answered',
            outcome: 'completed',
          },
        });
      if (command.start) {
        starts.push(command.start.text);
        started();
        return Response.json({ task: { id: 'next', status: 'running' } });
      }
      throw new Error('Unexpected fixture command');
    });
    await ready;
    await awaitSubmission(target);
    expect(starts).toEqual(['captured']);
    expect(queries.getQueryState(historyKey)?.isInvalidated).toBe(true);
    expect(queries.getQueryState(usageKey)?.isInvalidated).toBe(true);
  } finally {
    fixture.restore();
  }
});

test('an authoritative snapshot replaces pending deltas and releases its cached live body', async () => {
  const fixture = observerFixture();
  const { target } = fixture;
  try {
    const source = await fixture.start(
      async (_url: string | URL | Request, options?: RequestInit) =>
        Response.json(
          JSON.parse(String(options?.body)).fileSelections
            ? { fileSelections: { paths: [] } }
            : { state: { cursor: 'epoch:1', workspaceId: 'w' } }
        )
    );
    const emit = (name: string, data: object) =>
      source.dispatchEvent(new MessageEvent(name, { data: JSON.stringify(data) }));
    const identity = {
      workspaceId: 'w',
      sessionId: 's',
      taskId: 't',
      agent: 'main',
      generation: '1',
    };
    emit('event', {
      event: {
        ...identity,
        kind: 'assistant_delta',
        message: { role: 'assistant', text: 'first' },
      },
    });
    emit('snapshot', {
      snapshot: {
        cursor: 'epoch:2',
        workspaceId: 'w',
        drafts: [
          {
            taskId: identity.taskId,
            agent: identity.agent,
            generation: identity.generation,
            text: 'first',
          },
        ],
        activity: [],
      },
    });
    emit('event', {
      event: {
        ...identity,
        kind: 'assistant_delta',
        message: { role: 'assistant', text: ' second' },
      },
    });
    emit('event', {
      event: {
        ...identity,
        kind: 'progress',
        message: { role: 'assistant', text: 'first second' },
      },
    });
    expect(useWorkspaceStore.getState().drafts['t/main']?.text).toBe('first second');
    expect(queries.getQueryData(['state', 'w', 's'])).toEqual({
      cursor: 'epoch:2',
      workspaceId: 'w',
    });
    await waitSelections(target);
  } finally {
    fixture.restore();
  }
});
