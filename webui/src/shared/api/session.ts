// Purpose: Decode one browser authentication, appearance and build contract.
// Pattern: Side-effect-free HTTP query.
// Usage: Application bootstrap, observation reconnects and recovery probe this endpoint.
// Related: internal/serverapi/ui_auth.go, webui/src/shared/api/http.ts.
import { nativeJSON } from '@/shared/api/http';
import type { Appearance } from '@/shared/config';
import { failure } from '@/shared/lib/errors';

export async function browserSession(signal?: AbortSignal) {
  const { response, body: value } = await nativeJSON('/v1/ui/session', { signal });
  if (!response.ok) throw failure('network');
  if (
    typeof value !== 'object' ||
    value === null ||
    !('authenticated' in value) ||
    typeof value.authenticated !== 'boolean'
  )
    throw failure('invalid_response');
  const theme = 'desktopTheme' in value ? value.desktopTheme : null;
  const desktopTheme: Appearance | null =
    value.authenticated && (theme === 'dark' || theme === 'light' || theme === 'system')
      ? theme
      : null;
  return {
    authenticated: value.authenticated,
    views: value.authenticated && 'views' in value && value.views === true,
    desktopTheme,
    buildId: 'buildId' in value && typeof value.buildId === 'string' ? value.buildId : undefined,
  };
}
