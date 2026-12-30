// Purpose: Read revision-bound directory pages and share fresh visible listings with the tree.
// Pattern: TanStack Query options and a read-only lookup of the active listing.
// Usage: DirectoryColumn owns the paged listing. FolderDialog only borrows matching pages.
// Related: webui/src/pages/workspace/ui/files/directory-column.tsx, webui/src/pages/workspace/ui/files/folder-dialog.tsx.
import { type InfiniteData, infiniteQueryOptions } from '@tanstack/react-query';
import { call, queries } from '@/shared/api';

export const directoryPageSize = 200;
type Cursor = { offset: number; revision: string };

async function readPage(workspace: string, path: string, cursor: Cursor, signal: AbortSignal) {
  const directory = { path, ...cursor, limit: directoryPageSize };
  return (await call(workspace, { directory }, signal)).directory;
}

export function directoryOptions(workspace: string, path: string) {
  return infiniteQueryOptions({
    queryKey: ['directory', workspace, path],
    initialPageParam: { offset: 0, revision: '' },
    maxPages: 4,
    gcTime: 15000,
    queryFn: ({ pageParam, signal }) => readPage(workspace, path, pageParam, signal),
    getNextPageParam: (page) =>
      page.more ? { offset: page.nextOffset ?? 0, revision: page.revision ?? '' } : undefined,
    getPreviousPageParam: (first, _pages, param) =>
      param.offset > 0
        ? { offset: Math.max(0, param.offset - directoryPageSize), revision: first.revision ?? '' }
        : undefined,
  });
}

type Listing = InfiniteData<Awaited<ReturnType<typeof readPage>>, Cursor>;
export async function folderPage(
  workspace: string,
  path: string,
  cursor: Cursor,
  signal: AbortSignal
) {
  const { queryKey } = directoryOptions(workspace, path);
  const listing = queries.getQueryCache().find<Listing>({ queryKey, exact: true });
  if (listing?.isActive() && listing.state.fetchStatus === 'fetching' && listing.promise) {
    // A watcher can revalidate the listing while the tree is opening.
    // Join that read and check its revision before requesting another page.
    await listing.promise;
    signal.throwIfAborted();
  }
  if (
    listing?.isActive() &&
    !listing.isStale() &&
    listing.state.fetchStatus === 'idle' &&
    listing.state.status === 'success'
  ) {
    const data = listing.state.data;
    const index = data?.pageParams.findIndex((param) => param.offset === cursor.offset) ?? -1;
    const page = data?.pages[index];
    if (page?.revision && (!cursor.offset || cursor.revision === page.revision)) return page;
  }
  return readPage(workspace, path, cursor, signal);
}
