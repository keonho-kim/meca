// Purpose: Bound secondary views without displacing the active task controls.
// Pattern: Lazy workspace tab composition.
// Usage: WorkspaceShell supplies the persistent composer and editor handle.
// Related: webui/src/pages/workspace/ui/workspace-page.tsx, webui/src/pages/workspace/ui/usage/usage-dashboard.tsx.
import { Center } from '@astryxdesign/core/Center';
import { Layout, LayoutContent } from '@astryxdesign/core/Layout';
import { Spinner } from '@astryxdesign/core/Spinner';
import { lazy, type ReactNode, Suspense } from 'react';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { activeTask } from '@/pages/workspace/model/stream/task-state';
import type { WorkspaceState } from '@/pages/workspace/model/types';
import { useLocale } from '@/shared/i18n';
import { FeatureBoundary } from '@/shared/ui/recovery';

const Files = lazy(() => import('@/pages/workspace/ui/files/files'));
const Skills = lazy(() => import('@/pages/workspace/ui/skills/skills'));
const UsageDashboard = lazy(() => import('@/pages/workspace/ui/usage/usage-dashboard'));

export function WorkspacePanel({
  target,
  mode,
  composer,
  insert,
}: {
  target: Target;
  mode: Exclude<WorkspaceState['mode'], 'chat'>;
  composer: ReactNode;
  insert: (mention: string) => void;
}) {
  const t = useLocale();
  const running = useWorkspaceStore((s) => !!activeTask(target, s.tasks));
  return (
    <Layout
      height="fill"
      padding={0}
      content={
        <LayoutContent padding={0}>
          <FeatureBoundary key={mode}>
            <Suspense
              fallback={
                <Center padding={6}>
                  <Spinner label={t('loading')} />
                </Center>
              }
            >
              {mode === 'usage' ? (
                <UsageDashboard target={target} />
              ) : mode === 'files' ? (
                <Files target={target} />
              ) : (
                <Skills target={target} onInsert={insert} />
              )}
            </Suspense>
          </FeatureBoundary>
        </LayoutContent>
      }
      footer={mode !== 'usage' || running ? composer : undefined}
    />
  );
}
