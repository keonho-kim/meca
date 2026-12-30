// Purpose: Isolate live workspace observation, request access, cache and socket state.
// Pattern: Test-owned resource scope.
// Usage: Install before preparing fixtures and always restore in finally.
// Related: webui/tests/event-stream.ts, webui/src/pages/workspace/api/events.ts.
import { streamFetch, TestSocket } from '#test/event-stream';
import { observe } from '@/pages/workspace/api/events';
import { forgetConversation } from '@/pages/workspace/model/navigation/deletion';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { queries } from '@/shared/api';
import { requestAccessAllowed, setRequestAccess } from '@/shared/api/access-lifetime';

export function observerFixture(session = 's') {
  const target = { workspace: 'w', session };
  const access = requestAccessAllowed();
  const original = { fetch, WebSocket, state: useWorkspaceStore.getState() };
  const ready = Promise.withResolvers<TestSocket>();
  let stop: (() => void) | undefined;
  queries.clear();
  useWorkspaceStore.setState({ ...useWorkspaceStore.getInitialState(), selection: target }, true);
  TestSocket.all = [];
  TestSocket.ready = ready.resolve;
  globalThis.WebSocket = TestSocket as unknown as typeof WebSocket;
  function close() {
    stop?.();
    stop = undefined;
  }
  return {
    target,
    start(
      fetcher: Parameters<typeof streamFetch>[0] = async () =>
        Response.json({ state: { cursor: 'epoch:1', workspaceId: 'w' } })
    ) {
      globalThis.fetch = streamFetch(fetcher);
      stop = observe(target);
      return ready.promise;
    },
    close,
    restore() {
      close();
      forgetConversation(target);
      queries.clear();
      globalThis.fetch = original.fetch;
      globalThis.WebSocket = original.WebSocket;
      setRequestAccess(access);
      useWorkspaceStore.setState(original.state, true);
      TestSocket.all = [];
      TestSocket.ready = () => {};
    },
  };
}
