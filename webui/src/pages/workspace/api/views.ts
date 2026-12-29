// Purpose: Pull scoped, read-only previews only while a local viewer is open.
// Pattern: A selected PNG and its digest expire on unmount. No history or task payloads.
// Usage: The agent screen dialog controls lifetime through TanStack Query.
// Related: internal/serverapi/ui_views.go, webui/src/pages/workspace/ui/chat/live-views.tsx.
import type { Target } from '@/pages/workspace/model/store';
import { nativeRequest, readNativeJSON } from '@/shared/api';
import { failure } from '@/shared/lib/errors';

export interface AgentView {
  id: string;
  name: string;
  kind: 'browser' | 'desktop';
}
export interface Frame {
  png: Blob;
  unchanged?: number;
  digest: string;
  point?: number[];
}

export async function screens(target: Target, signal: AbortSignal) {
  const response = await nativeRequest('/v1/ui/views', {
    method: 'POST',
    json: { workspace: target.workspace, session: target.session },
    signal,
  });
  if (!response.ok) throw failure('network');
  const items = await readNativeJSON(response, signal);
  if (
    !Array.isArray(items) ||
    !items.every(
      (item) =>
        item &&
        typeof item.id === 'string' &&
        typeof item.name === 'string' &&
        (item.kind === 'desktop' || item.kind === 'browser')
    )
  )
    throw failure('invalid_response');
  return items as AgentView[];
}

export async function capture(
  target: Target,
  id: string,
  previous: Frame | null | undefined,
  signal: AbortSignal
): Promise<Frame | null> {
  const response = await nativeRequest('/v1/ui/views', {
    method: 'POST',
    json: { workspace: target.workspace, session: target.session, id },
    signal,
    headers: previous ? { 'X-Meca-Frame': previous.digest } : undefined,
  });
  if (!response.ok) throw failure('network');
  const digest = response.headers.get('X-Meca-Frame');
  if (!digest && response.status === 204) return previous ?? null;
  if (!digest) throw failure('invalid_response');
  const point = response.headers.get('X-Meca-Pointer')?.split(',').map(Number);
  if (response.status === 204 && previous?.digest === digest)
    return { ...previous, point, unchanged: Math.min(3, (previous.unchanged ?? 0) + 1) };
  if (response.headers.get('Content-Type') !== 'image/png') throw failure('invalid_response');
  const png = await response.blob();
  signal.throwIfAborted();
  return { png, digest, point };
}
