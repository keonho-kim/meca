// Purpose: Compose workspace navigation, live work areas and task controls after authentication.
// Pattern: Browser composition root.
// Usage: TanStack Router keeps App mounted while project/conversation routes change.
// Related: webui/src/pages/workspace/ui/navigation/workspace-toolbar.tsx, webui/src/pages/workspace/ui/navigation/sidebar.tsx, webui/src/pages/workspace/api/events.ts.

import { AppShell } from '@astryxdesign/core/AppShell';
import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { Center } from '@astryxdesign/core/Center';
import { ChatLayout } from '@astryxdesign/core/Chat';
import { Layout, LayoutContent, VStack } from '@astryxdesign/core/Layout';
import type { SideNavControlledCollapsible } from '@astryxdesign/core/SideNav';
import { Spinner } from '@astryxdesign/core/Spinner';
import { useQuery } from '@tanstack/react-query';
import { Activity, lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react';
import { dismissNotice, setServerLanguage, useServerSession } from '@/entities/server-session';
import { observeConversationCache } from '@/pages/workspace/api/cache-policy';
import { capabilitiesOptions, stateOptions } from '@/pages/workspace/api/queries';
import { useWorkspaceNavigation } from '@/pages/workspace/model/navigation/use-workspace-navigation';
import { targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';
import { observeUnsavedWork } from '@/pages/workspace/model/unsaved-work';
import { EmptyChat } from '@/pages/workspace/ui/chat/empty-chat';
import { chatWidth } from '@/pages/workspace/ui/chat/layout';
import { useSwarmPanel } from '@/pages/workspace/ui/chat/use-swarm-panel';
import { WorkIndicator } from '@/pages/workspace/ui/chat/work-indicator';
import { Composer, type ComposerHandle } from '@/pages/workspace/ui/composer/composer';
import { DiscardDialog } from '@/pages/workspace/ui/discard-dialog';
import { Sidebar } from '@/pages/workspace/ui/navigation/sidebar';
import { WorkspaceToolbar } from '@/pages/workspace/ui/navigation/workspace-toolbar';
import { WorkspacePanel } from '@/pages/workspace/ui/workspace-panel';
import { useLocale } from '@/shared/i18n';
import { describeError } from '@/shared/lib/errors';
import { discardRecoveryFile } from '@/shared/lib/reload';
import { FeatureBoundary } from '@/shared/ui/recovery';

const ExtensionWelcome = lazy(() =>
  import('@/pages/workspace/ui/settings/extensions').then((m) => ({ default: m.ExtensionWelcome }))
);
const Settings = lazy(() => import('@/pages/workspace/ui/settings/settings'));
const SwarmBoard = lazy(() => import('@/pages/workspace/ui/chat/swarm-board'));
const Chat = lazy(() =>
  import('@/pages/workspace/ui/chat/chat').then((module) => ({ default: module.Chat }))
);
const FolderPicker = lazy(() => import('@/pages/workspace/ui/navigation/folder-picker'));

export default function WorkspaceShell() {
  const composerInput = useRef<ComposerHandle>(null);
  useEffect(observeConversationCache, []);
  useEffect(observeUnsavedWork, []);
  const t = useLocale();
  const connected = useServerSession((s) => s.connected);
  const { target, composerTarget, workspaces, navigate, navigation, create } =
    useWorkspaceNavigation(connected);
  const mode = useWorkspaceStore((s) => s.mode),
    settings = useWorkspaceStore((s) => s.settings),
    picker = useWorkspaceStore((s) => s.picker);
  const notice = useServerSession((s) => s.notice);
  const native = useServerSession((s) => s.desktopTheme !== null);
  useEffect(() => {
    if (!connected)
      useWorkspaceStore.getState().set({
        settings: null,
        picker: false,
        drafts: {},
        events: [],
        statistics: null,
      });
  }, [connected]);
  const capabilities = useQuery({
    ...capabilitiesOptions,
    enabled: connected,
  });
  useEffect(() => {
    if (capabilities.data?.language) setServerLanguage(capabilities.data.language);
  }, [capabilities.data?.language]);
  const [scroller, setScroller] = useState<HTMLDivElement | null>(null);
  const [searchSlot, setSearchSlot] = useState<HTMLDivElement | null>(null);
  const starting = useWorkspaceStore((s) => !!s.startingSessions?.has(targetKey(target)));
  const [landing, setLanding] = useState(false);
  const { data: swarm } = useQuery({
    ...stateOptions(target),
    enabled: false,
    select: (state) => !!state.swarm,
  });
  const board = useSwarmPanel(!!target.session && !!swarm && mode === 'chat');
  const [isCollapsed, onCollapsedChange] = useState(false);
  const collapsible = useMemo<SideNavControlledCollapsible>(
    () => ({ isCollapsed, onCollapsedChange, hasButton: false }),
    [isCollapsed]
  );
  const composer = (
    <Composer
      ref={composerInput}
      key={`${composerTarget.workspace}/${composerTarget.session}`}
      target={composerTarget}
      onCreated={navigate}
      showStatus={mode === 'chat'}
    />
  );
  return (
    <AppShell
      variant="surface"
      height="fill"
      contentPadding={0}
      sideNav={
        <Sidebar
          workspaces={workspaces.data?.items ?? []}
          target={target}
          navigate={navigate}
          create={create}
          collapsible={collapsible}
        />
      }
      mobileNav={{ hasToggle: false }}
    >
      <Layout
        header={
          <WorkspaceToolbar
            target={target}
            workspaces={workspaces.data?.items ?? []}
            searchSlot={setSearchSlot}
            board={target.session && swarm && mode === 'chat' ? board : undefined}
          />
        }
        height="fill"
        padding={0}
        content={
          <LayoutContent
            padding={0}
            id="meca-work-area"
            role="tabpanel"
            aria-labelledby={`meca-tab-${mode}`}
          >
            {notice && (
              <Banner
                status="error"
                title={describeError(notice, t)}
                isDismissable
                onDismiss={dismissNotice}
              />
            )}
            {workspaces.error && <Button label={t('retry')} onClick={() => workspaces.refetch()} />}
            {mode === 'chat' ? (
              <VStack height="100%" width="100%" gap={0} align="center">
                {target.session && swarm && (
                  <Suspense fallback={null}>
                    <Activity mode={board.visible ? 'visible' : 'hidden'}>
                      <SwarmBoard key={target.session} target={target} ref={board.board} />
                    </Activity>
                  </Suspense>
                )}
                <Center width="100%" data-slot="message-window">
                  <ChatLayout
                    key={`${target.workspace}/${target.session}`}
                    ref={setScroller}
                    data-testid="workspace-body"
                    density={board.visible || !target.session || landing ? 'compact' : 'balanced'}
                    composer={composer}
                    data-landing={!target.session || (landing && !board.visible && !starting)}
                  >
                    <FeatureBoundary key={`chat:${target.workspace}/${target.session}`}>
                      <Suspense
                        fallback={
                          starting ? null : (
                            <Center padding={6}>
                              <Spinner label={t('loading')} />
                            </Center>
                          )
                        }
                      >
                        {target.session ? (
                          <Chat
                            target={target}
                            scroller={scroller}
                            searchSlot={searchSlot}
                            starting={starting}
                            onEmpty={setLanding}
                          />
                        ) : (
                          <Center width="100%">
                            <VStack width={chatWidth} gap={0}>
                              <EmptyChat workspace={target.workspace} navigate={navigate} />
                            </VStack>
                          </Center>
                        )}
                      </Suspense>
                    </FeatureBoundary>
                  </ChatLayout>
                  <WorkIndicator target={target} />
                </Center>
              </VStack>
            ) : (
              <WorkspacePanel
                target={target}
                mode={mode}
                composer={composer}
                insert={(mention) => composerInput.current?.insertSkill(mention)}
              />
            )}
          </LayoutContent>
        }
      />
      <Suspense fallback={null}>
        {native && connected && !settings && !picker && (
          <FeatureBoundary>
            <ExtensionWelcome />
          </FeatureBoundary>
        )}
        {settings && (
          <FeatureBoundary>
            <Settings settings={settings} onCreated={navigate} />
          </FeatureBoundary>
        )}
        {picker && (
          <FeatureBoundary>
            <FolderPicker navigate={navigate} />
          </FeatureBoundary>
        )}
      </Suspense>
      {navigation.status === 'blocked' && (
        <DiscardDialog
          onCancel={() => navigation.reset()}
          onDiscard={() => {
            discardRecoveryFile();
            navigation.proceed();
          }}
        />
      )}
    </AppShell>
  );
}
