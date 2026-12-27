// Purpose: Show one current-directory list to the right of the active file document.
// Pattern: Master/detail navigator with a cancellable directory observer.
// Usage: Header and !dir open this surface.
// Related: webui/src/pages/workspace/ui/files/directory-column.tsx, webui/src/pages/workspace/ui/files/file-document.tsx.

import { AlertDialog } from '@astryxdesign/core/AlertDialog';
import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { Center } from '@astryxdesign/core/Center';
import { EmptyState } from '@astryxdesign/core/EmptyState';
import { useMediaQuery } from '@astryxdesign/core/hooks';
import { Icon } from '@astryxdesign/core/Icon';
import { Layout, LayoutContent, LayoutPanel, VStack } from '@astryxdesign/core/Layout';
import { ToastViewport } from '@astryxdesign/core/Toast';
import { Files as FilesIcon, FolderOpen } from 'lucide-react';
import { Suspense, useEffect, useRef, useState } from 'react';
import { reportError } from '@/entities/server-session';
import { useFileEvents } from '@/pages/workspace/model/file-events';
import { mutateFile } from '@/pages/workspace/model/file-mutations';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { DirectoryColumn } from '@/pages/workspace/ui/files/directory-column';
import { EntryDialog, FolderDialog } from '@/pages/workspace/ui/files/entry-dialog';
import type { EntryAction } from '@/pages/workspace/ui/files/entry-row';
import { FileDocument } from '@/pages/workspace/ui/files/file-document';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { type FileMutationJson, queries } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
import { ApiError } from '@/shared/lib/errors';
import { discardRecoveryFile } from '@/shared/lib/reload';
export default function Files({ target }: { target: Target }) {
  const t = useLocale(),
    folder = useWorkspaceStore((s) => s.folder);
  const [current, setCurrent] = useState(folder),
    [file, setFile] = useState('');
  const [action, setAction] = useState<EntryAction | 'tree' | null>(null);
  const [watchEpoch, setWatchEpoch] = useState(0);
  const watcher = useFileEvents(target.workspace, current, file, watchEpoch);
  const watchError = watcher.error;
  const compact = useMediaQuery('(max-width: 1024px)');
  const [pending, setPending] = useState<{ run: () => void } | null>(null);
  const [mutating, setMutating] = useState(false);
  const mutation = useRef(false);
  const navigate = (run: () => void) => {
    if (useWorkspaceStore.getState().fileDirty) setPending({ run });
    else run();
  };
  useEffect(() => {
    setAction(null);
    setCurrent(folder);
    setFile('');
  }, [folder]);
  const open = (path: string, directory: boolean) => {
    useWorkspaceStore.getState().set({ fileDirty: false });
    if (directory) {
      setCurrent(path);
      setFile('');
    } else setFile(path);
  };
  const mutate = (change: FileMutationJson) => {
    const source = change.path;
    if (!source || mutation.current) return;
    const affectsFile = file === source || file.startsWith(`${source}/`);
    const run = async () => {
      if (mutation.current) return;
      mutation.current = true;
      setMutating(true);
      try {
        const result = await mutateFile(target, change);
        const destination = result.path;
        if (affectsFile) {
          useWorkspaceStore.getState().set({ fileDirty: false });
          setFile(destination ? destination + file.slice(source.length) : '');
        }
        await queries.invalidateQueries({
          queryKey: ['directory', target.workspace],
          refetchType: 'none',
        });
        if (result.errorCode)
          reportError(new ApiError(result.errorCode, result.errorMessage ?? ''));
        if (watchError)
          void queries.resetQueries({
            queryKey: ['directory', target.workspace, current],
            exact: true,
          });
      } catch (error) {
        reportError(error);
      } finally {
        mutation.current = false;
        setMutating(false);
      }
    };
    if (affectsFile)
      navigate(() => {
        void run();
      });
    else void run();
  };
  const listing = (
    <DirectoryColumn
      path={current}
      selectedFile={file}
      enabled={watcher.ready}
      target={target}
      busy={mutating}
      action={!!action}
      selectAction={setAction}
      mutate={mutate}
      refresh={() => {
        setWatchEpoch((value) => value + 1);
      }}
      open={(next, directory) => {
        if (mutation.current) return;
        if (!directory && next === file) return;
        navigate(() => open(next, directory));
      }}
    />
  );
  return (
    <>
      <Layout
        height="fill"
        padding={0}
        data-testid="files-workspace"
        data-enter="pane"
        content={
          <LayoutContent padding={0} isScrollable={!compact && !file} inert={mutating}>
            {watchError && <Banner status="warning" title={watchError} />}
            {file ? (
              <ToastViewport maxVisible={1} position="topEnd">
                <FileDocument
                  key={`${target.workspace}/${file}`}
                  target={target}
                  path={file}
                  externalRevision={watcher.revision}
                  showFiles={compact ? () => navigate(() => setFile('')) : undefined}
                />
              </ToastViewport>
            ) : compact ? (
              listing
            ) : (
              <Center minHeight="100%" padding={6}>
                <VStack gap={3} width="100%" maxWidth="32rem">
                  <PanelHeading title={current && current !== '.' ? current : t('files')} />
                  <EmptyState
                    title={t('fileUnavailable')}
                    icon={<Icon icon={FilesIcon} size="lg" />}
                    actions={
                      <Button
                        label={t('openFolder')}
                        icon={<Icon icon={FolderOpen} />}
                        onClick={() => setAction('tree')}
                      />
                    }
                  />
                </VStack>
              </Center>
            )}
          </LayoutContent>
        }
        end={
          !compact ? (
            <LayoutPanel width={300} padding={0} isScrollable={false}>
              {listing}
            </LayoutPanel>
          ) : undefined
        }
      />
      {action === 'tree' ? (
        <Suspense fallback={null}>
          <FolderDialog
            initial={current}
            close={() => setAction(null)}
            submit={(next) => {
              setAction(null);
              if (next !== current && !mutation.current) navigate(() => open(next, true));
            }}
          />
        </Suspense>
      ) : (
        action && <EntryDialog action={action} close={() => setAction(null)} mutate={mutate} />
      )}
      {pending && (
        <AlertDialog
          isOpen={!!pending}
          title={t('dirty')}
          description={t('unsavedFile')}
          onOpenChange={(open) => {
            if (!open) setPending(null);
          }}
          cancelLabel={t('keepEditing')}
          actionLabel={t('discard')}
          onAction={() => {
            discardRecoveryFile();
            pending.run();
            setPending(null);
          }}
        />
      )}
    </>
  );
}
