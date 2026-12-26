// Purpose: Verify conversation lifecycle facts refresh only the owning project's metadata.
// Pattern: Query projection boundary regression test.
// Usage: bun test src/pages/workspace/api/event-cache.test.ts.
// Related: webui/src/pages/workspace/api/event-cache.ts.
import { expect, test } from 'bun:test';
import { projectEventCache } from '@/pages/workspace/api/event-cache';
import { queries } from '@/shared/api';

test('remote conversation creation and closure refresh project listings without invalidating unrelated bodies', () => {
  try {
    for (const kind of ['session_opened', 'session_closed']) {
      queries.clear();
      const sessions = ['sessions', 'alpha'];
      const other = ['sessions', 'beta'];
      const history = ['history', 'beta', 'one', '0'];
      for (const key of [sessions, other, history, ['workspaces']]) queries.setQueryData(key, {});
      projectEventCache([{ kind, workspaceId: 'alpha', sessionId: 'new' }]);
      expect(queries.getQueryState(sessions)?.isInvalidated).toBe(true);
      expect(queries.getQueryState(['workspaces'])?.isInvalidated).toBe(true);
      expect(queries.getQueryState(other)?.isInvalidated).toBe(false);
      expect(queries.getQueryState(history)?.isInvalidated).toBe(false);
    }
  } finally {
    queries.clear();
  }
});

test('model changes and failed commits refresh their own state and credential availability', () => {
  try {
    for (const kind of ['model_changed', 'model_unavailable']) {
      queries.clear();
      const state = ['state', 'alpha', 'one'],
        other = ['state', 'beta', 'two'];
      for (const key of [state, other, ['capabilities']]) queries.setQueryData(key, {});
      projectEventCache([{ kind, workspaceId: 'alpha', sessionId: 'one' }]);
      expect(queries.getQueryState(state)?.isInvalidated).toBe(true);
      expect(queries.getQueryState(['capabilities'])?.isInvalidated).toBe(true);
      expect(queries.getQueryState(other)?.isInvalidated).toBe(false);
    }
  } finally {
    queries.clear();
  }
});

test('new durable records invalidate only the newest history window', () => {
  try {
    queries.clear();
    const latest = ['history', 'alpha', 'one', '0'],
      archive = ['history', 'alpha', 'one', '32'];
    queries.setQueryData(latest, {});
    queries.setQueryData(archive, {});
    projectEventCache([
      { kind: 'request_finished', workspaceId: 'alpha', sessionId: 'one', taskId: 'task' },
    ]);
    expect(queries.getQueryState(latest)?.isInvalidated).toBe(true);
    expect(queries.getQueryState(archive)?.isInvalidated).toBe(false);
  } finally {
    queries.clear();
  }
});

test('Swarm activity updates one row and recovers a missing revision', () => {
  const key = ['state', 'alpha', 'one'];
  const frame = { kind: 'swarm_changed', workspaceId: 'alpha', sessionId: 'one' };
  const rows = [
    { id: 'a', revision: 1, status: 'running' },
    { id: 'b', revision: 1, status: 'queued' },
  ];
  try {
    queries.setQueryData(key, { swarm: true });
    projectEventCache([{ ...frame, assignmentUpdate: { replace: true, rows } }]);
    const update = (revision: number) =>
      projectEventCache([
        { ...frame, assignmentUpdate: { rows: [{ ...rows[0], revision, phase: 'model' }] } },
      ]);
    update(2);
    update(1);
    expect(queries.getQueryData(key)).toEqual({
      swarm: true,
      assignments: [{ ...rows[0], revision: 2, phase: 'model' }, rows[1]],
    });
    expect(queries.getQueryState(key)?.isInvalidated).toBe(false);
    const retry = { ...rows[1], slot: 2, revision: 2, title: 'revised' };
    const next = { id: 'c', revision: 1, slot: 3, title: 'new' };
    projectEventCache([{ ...frame, assignmentUpdate: { rows: [retry, next] } }]);
    expect(queries.getQueryData<{ assignments: unknown[] }>(key)?.assignments.slice(1)).toEqual([
      retry,
      next,
    ]);
    update(3);
    expect(queries.getQueryData(key)).toMatchObject({
      assignments: [{ ...rows[0], revision: 3, phase: 'model' }, retry, next],
    });
    update(5);
    expect(queries.getQueryState(key)?.isInvalidated).toBe(true);
    projectEventCache([{ ...frame, assignmentUpdate: { replace: true, rows: [] } }]);
    expect(queries.getQueryData(key)).toMatchObject({ assignments: [] });
  } finally {
    queries.clear();
  }
});
