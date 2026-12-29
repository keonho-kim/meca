// Purpose: Wire React, Astryx, routing and query ownership for the embedded application.
// Pattern: Browser composition root.
// Usage: The static HTML entry imports this module.
// Related: webui/src/app/routes/application.tsx, webui/src/app/styles/theme.ts, webui/vite.config.ts.

import { InternationalizationProvider } from '@astryxdesign/core/i18n';
import { Theme } from '@astryxdesign/core/theme';
import { QueryClientProvider } from '@tanstack/react-query';
import { createRootRoute, createRoute, createRouter, RouterProvider } from '@tanstack/react-router';
import { StrictMode, useEffect, useLayoutEffect } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from '@/app/routes/application';
import { mecaTheme } from '@/app/styles/generated/meca';
import { reportError } from '@/entities/server-session';
import { consumeLaunch } from '@/features/server-access';
import { queries } from '@/shared/api';
import { useAppearance, useResolvedTheme } from '@/shared/config';
import { activateLanguage, useTranslationCatalog } from '@/shared/i18n';
import { failure } from '@/shared/lib/errors';
import { watchReload } from '@/shared/lib/reload';
import { Recovery } from '@/shared/ui/recovery';

const launch = consumeLaunch().catch(reportError);
const rootRoute = createRootRoute({ component: App, errorComponent: Recovery });
const home = createRoute({ getParentRoute: () => rootRoute, path: '/', component: () => null });
const workspace = createRoute({
  getParentRoute: () => rootRoute,
  path: '/w/$workspaceId',
  component: () => null,
});
const conversation = createRoute({
  getParentRoute: () => rootRoute,
  path: '/w/$workspaceId/c/$sessionId',
  component: () => null,
});
const router = createRouter({
  routeTree: rootRoute.addChildren([home, workspace, conversation]),
  basepath: '/ui',
  defaultPreload: false,
  defaultPendingMinMs: 0,
});
declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}

function Root() {
  useEffect(watchReload, []);
  const mode = useAppearance((s) => s.theme);
  const catalog = useTranslationCatalog();
  const resolvedTheme = useResolvedTheme(mode);
  useLayoutEffect(() => {
    document.documentElement.lang = catalog.locale;
    document.documentElement.dir = 'ltr';
  }, [catalog.locale]);
  return (
    <InternationalizationProvider locale={catalog.locale} messages={catalog.messages} dir="ltr">
      <Theme theme={mecaTheme} mode={resolvedTheme}>
        <QueryClientProvider client={queries}>
          <RouterProvider router={router} />
        </QueryClientProvider>
      </Theme>
    </InternationalizationProvider>
  );
}
const root = document.getElementById('root');
if (!root) throw new Error('Missing application root');
// Resolve the browser locale before painting the first translated screen.
async function mount(element: HTMLElement) {
  try {
    await Promise.all([activateLanguage('auto'), launch]);
  } catch {
    reportError(failure('locale_load'));
  }
  createRoot(element).render(
    <StrictMode>
      <Root />
    </StrictMode>
  );
}
void mount(root);
