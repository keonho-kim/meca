// Purpose: Exchange a one-use launch fragment and attach native-only window behavior.
// Pattern: Optional host adapter over the existing same-origin client.
// Usage: Application startup consumes the fragment before constructing browser history.
// Related: internal/serverapi/ui_desktop.go, webui/src/app/main.tsx.

import { reportError } from '@/entities/server-session';
import { nativeRequest } from '@/shared/api';
import { useAppearance } from '@/shared/config';
import { failure } from '@/shared/lib/errors';

export async function consumeLaunch() {
  if (location.pathname !== '/ui/' || !location.hash.startsWith('#launch=')) return;
  const ticket = location.hash.slice(8);
  history.replaceState(history.state, '', location.pathname);
  if (!/^[a-z2-7]+$/i.test(ticket)) throw failure('unauthorized');
  const response = await nativeRequest('/v1/ui/login', {
    method: 'POST',
    headers: { Authorization: `Launch ${ticket}` },
    signal: AbortSignal.timeout(15000),
  });
  if (!response.ok) throw failure('unauthorized');
}

async function send(
  json: { theme: string } | { link: string } | { workspace: string; path: string }
) {
  const response = await nativeRequest('/v1/ui/desktop', { method: 'POST', json });
  if (!response.ok) throw failure('network');
}

let connected = false;

export function revealAction(workspace: string, path: string) {
  if (!connected) return undefined;
  return () => void send({ workspace, path }).catch(reportError);
}
export function connectDesktop(theme: unknown) {
  if (connected || (theme !== 'dark' && theme !== 'light' && theme !== 'system')) return;
  connected = true;
  useAppearance.setState({ theme });
  useAppearance.subscribe((next, prev) => {
    if (next.theme !== prev.theme) void send({ theme: next.theme }).catch(reportError);
  });
  function follow(event: MouseEvent) {
    if (!(event.target instanceof Element)) return;
    const a = event.target.closest('a[href]');
    if (!(a instanceof HTMLAnchorElement) || a.hasAttribute('download')) return;
    if (a.origin === location.origin && a.target !== '_blank' && a.pathname.startsWith('/ui/'))
      return;
    event.preventDefault();
    if (event.isTrusted && (a.protocol === 'http:' || a.protocol === 'https:'))
      void send({ link: a.href }).catch(reportError);
  }
  document.addEventListener('click', follow, true);
  document.addEventListener(
    'auxclick',
    (event) => {
      if (event.button === 1) follow(event);
    },
    true
  );
  // A drop outside an accepting editor must never replace the application document.
  window.addEventListener('dragover', (e) => e.preventDefault());
  window.addEventListener('drop', (e) => e.preventDefault());
}
