// Purpose: Exchange a local launch fragment and send typed native actions.
// Pattern: Optional host adapter over the existing same-origin client.
// Usage: Application startup consumes the fragment before constructing browser history.
// Related: internal/serverapi/ui_desktop.go, webui/src/app/main.tsx.

import { nativeRequest } from '@/shared/api';
import { failure } from '@/shared/lib/errors';

export async function consumeLaunch() {
  if (location.pathname !== '/ui/' || !location.hash.startsWith('#launch=')) return;
  const ticket = location.hash.slice(8);
  history.replaceState(
    history.state,
    '',
    location.pathname + (location.search === '?monitor=1' ? location.search : '')
  );
  if (!/^[a-z2-7]+$/i.test(ticket)) throw failure('unauthorized');
  const response = await nativeRequest('/v1/ui/login', {
    method: 'POST',
    headers: { Authorization: `Launch ${ticket}` },
    signal: AbortSignal.timeout(15000),
  });
  if (!response.ok) throw failure('unauthorized');
}

export async function sendDesktop(
  json: { theme: string } | { link: string } | { workspace: string; path: string }
) {
  const response = await nativeRequest('/v1/ui/desktop', { method: 'POST', json });
  if (!response.ok) throw failure('network');
}
