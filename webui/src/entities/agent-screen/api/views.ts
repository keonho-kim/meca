// Purpose: Pull scoped, read-only previews only while a local viewer is open.
// Pattern: A selected PNG and its digest expire on unmount. No history or task payloads.
// Usage: The agent screen dialog controls lifetime through TanStack Query.
// Related: internal/serverapi/ui_views.go, webui/src/pages/workspace/ui/chat/live-views.tsx.
import { nativeRequest, readNativeJSON } from '@/shared/api';
import { failure } from '@/shared/lib/errors';

export type Target = { workspace: string; session: string } | 'room';

export interface AgentView {
  id: string;
  name: string;
  kind: 'browser' | 'desktop';
  revision?: number;
}
export interface Frame {
  png: Blob;
  unchanged?: number;
  digest: string;
  point?: number[];
}

export type Screens = { views: AgentView[]; revision: string | null; language: string | null };

export async function screens(
  target: Target,
  signal: AbortSignal,
  previous?: Screens
): Promise<Screens> {
  const response = await nativeRequest(target === 'room' ? '/v1/ui/monitor' : '/v1/ui/views', {
    method: 'POST',
    json:
      target === 'room'
        ? { action: 'list' }
        : { workspace: target.workspace, session: target.session },
    signal,
    headers: previous?.revision ? { 'X-Meca-Views': previous.revision } : undefined,
  });
  if (!response.ok) throw failure('network');
  if (response.status === 204 && previous) return previous;
  const items = await readNativeJSON(response, signal);
  if (
    !Array.isArray(items) ||
    !items.every(
      (item) =>
        item &&
        typeof item.id === 'string' &&
        typeof item.name === 'string' &&
        (item.revision === undefined || Number.isSafeInteger(item.revision)) &&
        (item.kind === 'desktop' || item.kind === 'browser')
    )
  )
    throw failure('invalid_response');
  return {
    views: items as AgentView[],
    revision: response.headers.get('X-Meca-Views'),
    language: response.headers.get('X-Meca-Language'),
  };
}

export async function capture(
  target: Target,
  id: string,
  previous: Frame | null | undefined,
  signal: AbortSignal
): Promise<Frame | null> {
  const response = await nativeRequest(target === 'room' ? '/v1/ui/monitor' : '/v1/ui/views', {
    method: 'POST',
    json:
      target === 'room'
        ? { action: 'capture', id }
        : { workspace: target.workspace, session: target.session, id },
    signal,
    priority: 'low',
    headers: previous ? { 'X-Meca-Frame': previous.digest } : undefined,
  });
  if (!response.ok) throw failure('network');
  const digest = response.headers.get('X-Meca-Frame');
  // A busy agent can preempt the current preview. Keep the last frame but
  // poll promptly again if the previous screen had gone idle.
  if (!digest && response.status === 204)
    return previous?.unchanged ? { ...previous, unchanged: 0 } : (previous ?? null);
  if (!digest) throw failure('invalid_response');
  const point = response.headers.get('X-Meca-Pointer')?.split(',').map(Number);
  if (response.status === 204 && previous?.digest === digest)
    return { ...previous, point, unchanged: Math.min(3, (previous.unchanged ?? 0) + 1) };
  if (response.headers.get('Content-Type') !== 'image/png') throw failure('invalid_response');
  const png = await response.blob();
  signal.throwIfAborted();
  return { png, digest, point };
}

export async function openRoom() {
  const response = await nativeRequest('/v1/ui/monitor', {
    method: 'POST',
    json: { action: 'open' },
  });
  if (!response.ok) throw failure('network');
}

export async function roomPreference(signal?: AbortSignal, enabled?: boolean) {
  const response = await nativeRequest('/v1/ui/monitor', {
    method: 'POST',
    signal,
    json: enabled === undefined ? { action: 'status' } : { action: 'configure', enabled },
  });
  if (!response.ok) throw failure('network');
  const result = await readNativeJSON(response, signal);
  if (typeof result !== 'boolean') throw failure('invalid_response');
  return result;
}
