// Purpose: Present a virtualized directory and route visible entry actions to the workspace.
// Pattern: Query-backed collection view.
// Usage: Files mounts one current folder and owns its navigation and refresh effects.
// Related: webui/src/pages/workspace/ui/files/files.tsx, webui/src/pages/workspace/model/file-references.ts.

import { Button } from '@astryxdesign/core/Button';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { HStack, Layout, LayoutContent, VStack } from '@astryxdesign/core/Layout';
import { Skeleton } from '@astryxdesign/core/Skeleton';
import { Text } from '@astryxdesign/core/Text';
import { PointerActivationConstraints } from '@dnd-kit/dom';
import { DragDropProvider, KeyboardSensor, PointerSensor } from '@dnd-kit/react';
import { useInfiniteQuery } from '@tanstack/react-query';
import { useVirtualizer } from '@tanstack/react-virtual';
import { FolderTree, RefreshCw } from 'lucide-react';
import { useCallback, useMemo, useRef, useState } from 'react';
import { reportError } from '@/entities/server-session';
import { directoryOptions } from '@/pages/workspace/api/directory';
import { parentDirectory } from '@/pages/workspace/model/directory-trail';
import { selectReference } from '@/pages/workspace/model/file-references';
import { type Target, targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';
import { DirectoryBreadcrumbs } from '@/pages/workspace/ui/files/directory-breadcrumbs';
import {
  type EntryAction,
  EntryRow,
  ParentFolderButton,
} from '@/pages/workspace/ui/files/entry-row';
import { useFocusedRange } from '@/pages/workspace/ui/focused-range';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { type FileMutationJson, queries } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
import { VirtualWindow } from '@/shared/ui/virtual-window';

const entrySensors = [
  PointerSensor.configure({
    activationConstraints: (event) =>
      event.pointerType === 'touch'
        ? [new PointerActivationConstraints.Delay({ value: 250, tolerance: 5 })]
        : [new PointerActivationConstraints.Distance({ value: 6 })],
  }),
  KeyboardSensor.configure({
    preventActivation: (event) => !event.altKey || event.key !== ' ',
  }),
];
export function DirectoryColumn({
  path,
  selectedFile,
  target,
  open,
  enabled,
  refresh,
  busy,
  mutate,
  action,
  selectAction,
}: {
  path: string;
  selectedFile: string;
  target: Target;
  open: (path: string, directory: boolean) => void;
  enabled: boolean;
  refresh: () => void;
  busy: boolean;
  mutate: (change: FileMutationJson) => void;
  action: boolean;
  selectAction: (next: EntryAction | 'tree') => void;
}) {
  const t = useLocale(),
    ref = useRef<HTMLDivElement>(null);
  const selected = useWorkspaceStore((s) => s.inputs[targetKey(target)]?.paths);
  const dragged = useRef<{ path: string; revision: string } | null>(null);
  const [draggedName, setDraggedName] = useState(''),
    [menuName, setMenuName] = useState('');
  const page = useInfiniteQuery({ ...directoryOptions(target.workspace, path), enabled });
  const entries = useMemo(() => page.data?.pages.flatMap((v) => v.items ?? []) ?? [], [page.data]);
  const selectedPaths = useMemo(() => new Set(selected), [selected]);
  const keys = useMemo(() => entries.map((entry, index) => entry.name ?? index), [entries]);
  const pinned = useMemo(() => [draggedName, menuName], [draggedName, menuName]);
  const { rangeExtractor, setFocused } = useFocusedRange(keys, pinned);
  const getItemKey = useCallback((index: number) => keys[index] ?? index, [keys]);
  const virtual = useVirtualizer({
    count: entries.length,
    getScrollElement: () => ref.current,
    estimateSize: () => 36,
    overscan: 8,
    rangeExtractor,
    getItemKey,
  });
  const base = page.data?.pages[0]?.path?.replace(/\/$/, '') || path.replace(/\/$/, '');
  const parent = parentDirectory(base);
  const join = (name: string) => `${base}/${name}`.replace(/^\.\//, '');
  return (
    <DragDropProvider
      sensors={entrySensors}
      onDragStart={({ operation }) => {
        const source = operation.source?.data;
        dragged.current =
          typeof source?.path === 'string' && typeof source.revision === 'string'
            ? { path: source.path, revision: source.revision }
            : null;
        setDraggedName(
          entries.find((entry) => join(entry.name ?? '') === dragged.current?.path)?.name ?? ''
        );
      }}
      onDragEnd={({ operation, canceled }) => {
        const source = dragged.current;
        dragged.current = null;
        setDraggedName('');
        const folder = operation.target?.data.folder;
        if (canceled || busy || !source || typeof folder !== 'string' || folder === source.path)
          return;
        mutate({ path: source.path, revision: source.revision, folder });
      }}
    >
      <Layout
        data-testid="directory-column"
        height="fill"
        padding={0}
        header={
          <VStack padding={3} gap={2}>
            <HStack gap={2} align="center">
              <VStack width="100%" gap={0}>
                <PanelHeading title={t('fileWorkspace')} />
              </VStack>
              <IconButton
                label={t('folderTree')}
                variant="ghost"
                icon={<Icon icon={FolderTree} />}
                isDisabled={busy}
                onClick={() => selectAction('tree')}
              />
              <IconButton
                label={t('refresh')}
                variant="ghost"
                icon={<Icon icon={RefreshCw} />}
                onClick={refresh}
              />
            </HStack>
            <HStack gap={2} align="center" data-testid="directory-location">
              {parent && (
                <ParentFolderButton path={parent} open={() => open(parent, true)} busy={busy} />
              )}
              <DirectoryBreadcrumbs
                path={page.data?.pages[0]?.path ?? path}
                open={(path) => open(path, true)}
                busy={busy}
              />
            </HStack>
          </VStack>
        }
        content={
          <LayoutContent
            padding={0}
            ref={ref}
            onBlurCapture={(event) => {
              if (!event.currentTarget.contains(event.relatedTarget) && !action) setFocused(null);
            }}
          >
            {page.error && (
              <Button
                type="button"
                onClick={() =>
                  queries.resetQueries({
                    queryKey: ['directory', target.workspace, path],
                    exact: true,
                  })
                }
                label={`${String(t('readError'))} \u00B7 ${String(t('retry'))}`}
                variant="ghost"
              >
                {t('readError')} · {t('retry')}
              </Button>
            )}
            <VStack gap={0}>
              {page.hasPreviousPage && (
                <Button
                  label={t('pagePrevious')}
                  onClick={() => page.fetchPreviousPage()}
                  isDisabled={page.isFetchingPreviousPage}
                />
              )}
              {page.isPending && (
                <VStack role="status" aria-label={t('loading')} gap={4}>
                  <Skeleton height={14} />
                  <Skeleton height={14} />
                  <Skeleton height={14} />
                </VStack>
              )}
              {page.isSuccess && !entries.length && (
                <VStack padding={4} align="center">
                  <Text color="secondary">{t('noFile')}</Text>
                </VStack>
              )}
              <VStack gap={0}>
                <VirtualWindow window={virtual.getVirtualItems()} total={virtual.getTotalSize()}>
                  {(row) => {
                    const entry = entries[row.index];
                    if (!entry?.name) return null;
                    const file = join(entry.name);
                    return (
                      <EntryRow
                        key={file}
                        index={row.index}
                        measure={virtual.measureElement}
                        onFocus={() => setFocused(entry.name ?? '')}
                        onMenuChange={(open) => setMenuName(open ? (entry.name ?? '') : '')}
                        entry={{
                          path: file,
                          name: entry.name,
                          directory: !!entry.directory,
                          revision: page.data?.pages[0]?.revision ?? '',
                        }}
                        busy={busy}
                        isCurrent={file === selectedFile}
                        referenced={selectedPaths.has(file + (entry.directory ? '/' : ''))}
                        canReference={!!target.session}
                        open={open}
                        reference={(path, enabled) => {
                          void selectReference(target, path, enabled).catch(reportError);
                        }}
                        selectAction={selectAction}
                      />
                    );
                  }}
                </VirtualWindow>
              </VStack>
              {page.hasNextPage && (
                <Button
                  type="button"
                  onClick={() => page.fetchNextPage()}
                  label={String(t('loadMore'))}
                  variant="ghost"
                  isDisabled={page.isFetchingNextPage}
                >
                  {t('loadMore')}
                </Button>
              )}
            </VStack>
          </LayoutContent>
        }
      />
    </DragDropProvider>
  );
}
