// Purpose: Reject mixed or misclassified rendering bodies at every browser receive boundary.
// Pattern: Runtime wire-contract regressions with hostile but deterministic payloads.
// Usage: bun test src/shared/api/transcript.test.ts.
// Related: webui/src/shared/api/transcript.ts, webui/src/shared/api/reply.ts.
import { expect, test } from 'bun:test';
import { parseHistory, parseNotification, parseSnapshot } from '@/shared/api/transcript';

function parseEvent(event: unknown) {
  return parseNotification({ event }).event;
}

test('presentation identifiers retain their positive uint64 range and fixed decimal width', () => {
  for (const sequence of [1n, 18446744073709551615n]) {
    const event = {
      kind: 'request_started',
      presentation: `run.${sequence.toString().padStart(20, '0')}`,
    };
    expect(parseEvent(event)).toEqual(event);
  }
  for (const presentation of [
    `run.${'0'.repeat(20)}`,
    'run.18446744073709551616',
    'run.1',
    'run.extra.00000000000000000001',
    null,
  ])
    expect(() => parseEvent({ kind: 'request_started', presentation })).toThrow();
});

test('fixed notices reject free text and messages cannot masquerade as lifecycle events', () => {
  for (const code of ['RETRYING', 'COMPACTION_STARTED', 'COMPACTION_FINISHED'] as const) {
    const kind = (
      {
        RETRYING: 'retry',
        COMPACTION_STARTED: 'compaction_started',
        COMPACTION_FINISHED: 'compaction_finished',
      } as Record<string, string>
    )[code];
    const safe = { kind, notice: { code } };
    expect(parseEvent(safe)).toEqual(safe);
    for (const mixed of [
      { ...safe, text: 'AGENT_TEXT' },
      { ...safe, notice: { code, text: 'AGENT_TEXT' } },
      { ...safe, message: { role: 'assistant', text: 'AGENT_TEXT' } },
    ]) {
      expect(() => parseEvent(mixed)).toThrow();
      expect(() => parseSnapshot({ activity: [mixed] })).toThrow();
    }
  }
  expect(() =>
    parseEvent({ kind: 'team_notice', message: { role: 'assistant', text: 'joined' } })
  ).toThrow();
  expect(() =>
    parseEvent({ kind: 'future', message: { role: 'assistant', text: 'unknown' } })
  ).toThrow();
});
test('history rejects hybrid rows, wrong numbers and incompatible terminal bodies', () => {
  const completion = {
    status: 'COMPLETED',
    statistics: {
      modelWaitMillis: '50',
      preparationMillis: '120',
      elapsedMillis: '1000',
      usage: { input: '3', output: '4' },
    },
  };
  const row = { sequence: '7', completion };
  const page = { through: '7', items: [row] };
  expect(() => parseHistory(page)).not.toThrow();
  for (const bad of [
    { ...row, message: { role: 'assistant', text: 'mixed' } },
    { ...row, event: { kind: 'team_work', work: { summary: 'mixed' } } },
    { ...row, text: 'untyped free text' },
    { ...row, completion: { ...completion, reason: 'free reason' } },
    { ...row, completion: { status: 'AGENT_TEXT' } },
    {
      ...row,
      completion: { status: 'COMPLETED', statistics: { usage: { output: 'AGENT_TEXT' } } },
    },
  ])
    expect(() => parseHistory({ through: '7', items: [bad] })).toThrow();
  expect(() => parseHistory({ through: '6', items: [row] })).toThrow();
});
test('team work stays typed and parsing preserves message content', () => {
  const work = {
    kind: 'team_work',
    historySequence: '8',
    agent: 'Hana',
    work: {
      summary: 'I own the API.',
      details: { revision: '1', paths: ['api/'], contract: 'Check errors.' },
    },
  };
  expect(parseEvent(work)).toEqual(work);
  expect(() => parseSnapshot({ activity: [work] })).not.toThrow();
  expect(() => parseEvent({ ...work, notice: { code: 'RETRYING' } })).toThrow();
  expect(() => parseEvent({ ...work, kind: 'retry' })).toThrow();
});

test('code parents and execution counts survive stream and history validation', () => {
  const event = {
    kind: 'tool_succeeded',
    runId: 'run',
    tool: { executionId: 'inner', parentExecutionId: 'code', name: 'write_file' },
  };
  expect(parseEvent(event)).toEqual(event);
  const page = {
    through: '2',
    items: [
      { sequence: '1', event },
      {
        sequence: '2',
        completion: {
          status: 'COMPLETED',
          statistics: { codeExecutions: '1', toolExecutions: '2' },
        },
      },
    ],
  };
  expect(() => parseHistory(page)).not.toThrow();
  expect(() => parseEvent({ ...event, tool: { ...event.tool, parentExecutionId: 1 } })).toThrow();
  expect(() => parseSnapshot({ execution: { statistics: { codeExecutions: '-1' } } })).toThrow();
});

test('Swarm preserves a suspended handoff in live updates and restored snapshots', () => {
  const rows = Array.from({ length: 64 }, (_, i) => ({
    id: String(i + 1),
    time: '10:20:30',
    title: 'Review',
    status: 'completed',
    revision: 8,
    attempt: 4,
    mode: 'single',
  }));
  const event = { kind: 'swarm_changed', assignmentUpdate: { replace: true, rows } };
  expect(parseEvent(event)).toEqual(event);
  const next = { ...rows[63], status: 'suspended', sourceTask: 62, revision: 9 };
  const update = { kind: 'swarm_changed', assignmentUpdate: { replace: false, rows: [next] } };
  expect(parseEvent(update)).toEqual(update);
  expect(() => parseSnapshot({ assignments: [next] })).not.toThrow();
  expect(() => parseSnapshot({ assignments: [{ ...next, status: 'unknown' }] })).toThrow();
});

test('task effects survive stream parsing without using tool arguments', () => {
  const effect = { kind: 'delegated', count: 4 };
  const event = { kind: 'tool_succeeded', tool: { name: 'delegate', effect } };
  expect(parseEvent(event)?.tool?.effect).toEqual(effect);
  expect(() =>
    parseEvent({ ...event, tool: { ...event.tool, effect: { ...effect, count: -1 } } })
  ).toThrow();
});
