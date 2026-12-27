// Purpose: Reuse the same bounded session pages in the sidebar and the opening table.
// Pattern: Shared infinite query with cursor and workspace isolation.
// Usage: Only mounted workspace lists request last-message previews.
// Related: webui/src/pages/workspace/ui/navigation/workspace-sessions.tsx.
import { infiniteQueryOptions } from '@tanstack/react-query';
import { call } from '@/shared/api';

export const sessionPages = (workspace: string) =>
  infiniteQueryOptions({
    queryKey: ['sessions', workspace],
    initialPageParam: '',
    enabled: !!workspace,
    maxPages: 4,
    gcTime: 15000,
    queryFn: async ({ pageParam, signal }) =>
      (
        await call(
          workspace,
          { listSessions: { cursor: pageParam, limit: 50, includeRequest: true } },
          signal
        )
      ).sessions,
    getNextPageParam: (page) => page.nextCursor || undefined,
  });
