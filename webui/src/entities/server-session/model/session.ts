// Purpose: Own native server authentication lifetime, language and safe failure feedback.
// Pattern: Narrow Zustand session store.
// Usage: App startup, login and workspace actions share this session.
// Related: webui/src/shared/lib/errors/index.ts.

import { create } from 'zustand';
import { queries, requestAccessAllowed, setRequestAccess } from '@/shared/api';
import type { Appearance } from '@/shared/config';
import { activateLanguage } from '@/shared/i18n';
import { ApiError, captureError, failure, isCancelled } from '@/shared/lib/errors';

interface ServerSession {
  connected: boolean;
  views: boolean;
  desktopTheme: Appearance | null;
  language: string;
  notice: Error | string;
}
export const useServerSession = create<ServerSession>(() => ({
  connected: false,
  views: false,
  desktopTheme: null,
  language: 'auto',
  notice: '',
}));
export function establishSession(
  language?: string,
  desktopTheme: Appearance | null = null,
  views = false
) {
  const restoring = !requestAccessAllowed();
  setRequestAccess(true);
  useServerSession.setState({
    connected: true,
    views,
    desktopTheme,
    notice: '',
    ...(language ? { language } : {}),
  });
  if (restoring) void queries.resetQueries();
  if (language) return activateLanguage(language).catch(() => reportError(failure('locale_load')));
}
export function setServerLanguage(language: string) {
  useServerSession.setState({ language });
  void activateLanguage(language).catch(() => reportError(failure('locale_load')));
}
export function dismissNotice() {
  useServerSession.setState({ notice: '' });
}
export function reportError(error: unknown) {
  if (isCancelled(error)) return;
  if (error instanceof ApiError && error.code === 'unauthorized' && requestAccessAllowed()) {
    setRequestAccess(false);
    void queries.cancelQueries();
    queries.clear();
  }
  useServerSession.setState({
    notice: captureError(error),
    ...(error instanceof ApiError && error.code === 'unauthorized'
      ? { connected: false, views: false, desktopTheme: null }
      : {}),
  });
}
