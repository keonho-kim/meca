// Purpose: Limit OS links, appearance writes and document handlers to one native session.
// Pattern: React effect with owned subscriptions.
// Usage: The application mounts the window adapter. File controls use the same session state.
// Related: webui/src/features/server-access/api/desktop.ts, webui/src/entities/server-session/model/session.ts.
import { useLayoutEffect } from 'react';
import { reportError, useServerSession } from '@/entities/server-session';
import { sendDesktop } from '@/features/server-access/api/desktop';
import { useAppearance } from '@/shared/config';

export function useRevealFile(workspace: string, path: string) {
  const native = useServerSession((s) => s.desktopTheme !== null);
  return native ? () => void sendDesktop({ workspace, path }).catch(reportError) : undefined;
}

export function useDesktopWindow() {
  const theme = useServerSession((s) => s.desktopTheme);
  useLayoutEffect(() => {
    if (!theme) return;
    const lifetime = new AbortController();
    const { signal } = lifetime;
    const browser = useAppearance.getState();
    useAppearance.setState({
      theme,
      persist(next) {
        void sendDesktop({ theme: next }).catch(reportError);
      },
    });
    function follow(event: MouseEvent) {
      if (!(event.target instanceof Element)) return;
      const a = event.target.closest('a[href]');
      if (!(a instanceof HTMLAnchorElement) || a.hasAttribute('download')) return;
      if (a.origin === location.origin && a.target !== '_blank' && a.pathname.startsWith('/ui/'))
        return;
      event.preventDefault();
      if (event.isTrusted && (a.protocol === 'http:' || a.protocol === 'https:'))
        void sendDesktop({ link: a.href }).catch(reportError);
    }

    document.addEventListener('click', follow, { capture: true, signal });
    document.addEventListener(
      'auxclick',
      (event) => {
        if (event.button === 1) follow(event);
      },
      { capture: true, signal }
    );
    window.addEventListener('dragover', (e) => e.preventDefault(), { signal });
    window.addEventListener('drop', (e) => e.preventDefault(), { signal });
    return () => {
      lifetime.abort();
      useAppearance.setState(browser, true);
    };
  }, [theme]);
}
