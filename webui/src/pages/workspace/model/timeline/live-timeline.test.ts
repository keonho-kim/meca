// Purpose: Verify interleaved generation and activity order, including reconnect snapshots.
// Pattern: Pure presentation regression.
// Usage: Bun runs this with the workspace model tests.
// Related: webui/src/pages/workspace/model/timeline/live-timeline.ts.
import { expect, test } from 'bun:test';
import { draftPositions } from '@/pages/workspace/model/stream/draft-positions';
import { snapshotDrafts } from '@/pages/workspace/model/stream/stream-drafts';
import { commandCounts } from '@/pages/workspace/model/timeline/command-runs';
import { liveTimeline } from '@/pages/workspace/model/timeline/live-timeline';
import type { Draft } from '@/pages/workspace/model/types';
import type { EventJson } from '@/shared/api';

const draft: Draft = {
  task: 't',
  agent: 'a',
  generation: '2',
  text: '',
  thinking: 'Next thought',
  truncated: false,
  startSequence: '8',
};
const tool: EventJson = {
  taskId: 't',
  agent: 'a',
  runId: 'r',
  sequence: '3',
  kind: 'tool_started',
  tool: { executionId: 'exec', name: 'load_skill', batchId: 'wave' },
};
const notice: EventJson = {
  taskId: 't',
  agent: 'a',
  sequence: '6',
  kind: 'skill_loaded',
  notice: { code: 'SKILL_READ', skill: { name: 'design' } },
};

test('a prior tool and skill remain before the next generation', () => {
  const entries = liveTimeline(draftPositions({ draft }), [tool, notice], []);
  expect(entries.map((entry) => entry.kind)).toEqual(['activity', 'activity', 'draft']);
});
test('tool completion updates its original slot rather than moving beneath a newer thought', () => {
  const done = { ...tool, sequence: '12', kind: 'tool_succeeded' };
  const entries = liveTimeline(draftPositions({ draft }), [tool, notice, done], []);
  expect(entries.map((entry) => entry.kind)).toEqual(['activity', 'activity', 'draft']);
  expect(entries[0]?.kind === 'activity' && entries[0].events[0]).toEqual(done);
});
test('snapshot sources use publication order rather than alphabetical agent order', () => {
  const drafts = snapshotDrafts(
    {
      drafts: [
        { taskId: 't', agent: 'a', generation: '2', startSequence: '8', thinking: 'Later' },
        { taskId: 't', agent: 'z', generation: '1', startSequence: '2', thinking: 'Earlier' },
      ],
    },
    1
  );
  const entries = liveTimeline(draftPositions(drafts), [notice], []);
  expect(entries.map((entry) => entry.kind)).toEqual(['draft', 'activity', 'draft']);
  expect(entries[0]?.kind === 'draft' && entries[0].draft.agent).toBe('z');
});

test('a new request does not jump ahead of a previous request awaiting history handoff', () => {
  const older = { ...draft, task: 'old', startSequence: '100' };
  const newer = { ...draft, task: 'new', startSequence: '2' };
  const entries = liveTimeline(draftPositions({ newer, older }), [], [], ['old', 'new']);
  expect(entries[0]?.kind === 'draft' && entries[0].draft.task).toBe('old');
});

test('a draft breaks a command run even during a saved-to-live handoff', () => {
  const call = (id: string, seq: string): EventJson => ({
    ...tool,
    sequence: seq,
    tool: { name: 'codemode', executionId: id, phase: 'TOOL_PHASE_SUCCEEDED' },
  });
  const saved = [{ sequence: '1', event: call('a', '1') }];
  const live = [call('b', '3'), call('c', '10')];
  const together = liveTimeline([], live, saved);
  expect(together).toHaveLength(1);
  const timeline = liveTimeline(draftPositions({ draft }), live, saved);
  expect(timeline.map((e) => e.kind)).toEqual(['history', 'draft', 'history']);
  const row = timeline[0];
  expect(row?.kind === 'history' && 'item' in row.row && row.row.tools?.length).toBe(2);
});

test('parallel commands use their own outcomes and do not count a wrapper twice', () => {
  const parent: EventJson = {
    tool: { name: 'codemode', executionId: 'p', phase: 'TOOL_PHASE_FAILED' },
  };
  const phases = ['TOOL_PHASE_RUNNING', 'TOOL_PHASE_FAILED', 'TOOL_PHASE_SUCCEEDED'] as const;
  const children = phases.map((phase, i) => ({
    tool: { parentExecutionId: 'p', executionId: String(i), phase },
  }));
  expect(commandCounts([parent, ...children])).toMatchObject({ running: 1, error: 1, complete: 1 });
  expect(commandCounts([parent]).error).toBe(1);
});

test('delegation remains distinct from routine file, image and web activity', () => {
  const actions = [
    'delegate',
    'read_file',
    'view_image',
    'browser_action',
    'web_fetch',
    'execute_command',
    'resume_task',
  ];
  const counts = commandCounts(
    actions.map((name, i) => ({
      tool: { name, executionId: String(i), phase: 'TOOL_PHASE_SUCCEEDED' },
    }))
  );
  expect(counts.actions.get('actionCommands')).toBe(5);
  expect(counts.actions.get('actionDelegate')).toBe(1);
  expect(counts.actions.get('actionResume')).toBe(1);
});

test('a confirmed stop replaces its request even when history lists the script first', () => {
  const stop: EventJson = {
    kind: 'tool_succeeded',
    tool: {
      name: 'stop',
      executionId: 'stop',
      parentExecutionId: 'p',
      phase: 'TOOL_PHASE_SUCCEEDED',
      effect: { kind: 'stopRequested', target: '#3' },
    },
  };
  const script: EventJson = {
    kind: 'tool_succeeded',
    tool: {
      name: 'codemode',
      executionId: 'p',
      phase: 'TOOL_PHASE_SUCCEEDED',
      effect: { kind: 'stopped', target: '#3' },
    },
  };
  for (const events of [
    [stop, script],
    [script, stop],
  ]) {
    const { effects } = commandCounts(events);
    expect([...effects.values()]).toMatchObject([{ key: 'effect_stopped', target: '#3' }]);
  }
});

test('a final process event supersedes delayed start events in one command group', () => {
  const task = { name: 'execute_command', executionId: 'script-1', parentExecutionId: 'code' };
  const launch: EventJson = {
    kind: 'tool_succeeded',
    tool: { ...task, phase: 'TOOL_PHASE_RUNNING', effect: { kind: 'processStarted' } },
  };
  const end: EventJson = {
    kind: 'command_finished',
    tool: { ...task, phase: 'TOOL_PHASE_SUCCEEDED' },
  };
  expect(commandCounts([launch]).running).toBe(0);
  expect(commandCounts([launch, end, launch])).toMatchObject({ running: 0, complete: 1 });
});
