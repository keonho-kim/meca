// Purpose: Authenticate and revoke the native server cookie without storing bearer tokens.
// Pattern: Same-origin authentication adapter.
// Usage: Server-access actions call these endpoints.
// Related: internal/serverapi/ui_auth.go.

import { browserSession, nativeRequest } from '@/shared/api';
import { failure } from '@/shared/lib/errors';
export async function login(token: string) {
  const value = token
    .trim()
    .replace(/^Server token:\s*/, '')
    .trim();
  const response = await nativeRequest('/v1/ui/login', {
    method: 'POST',
    headers: { Authorization: `Bearer ${value}` },
  });
  await response.body?.cancel();
  if (!response.ok) throw failure(response.status === 403 ? 'forbidden' : 'network');
  const session = await browserSession();
  if (!session.authenticated) throw failure('browser_cookie');
  return session;
}
