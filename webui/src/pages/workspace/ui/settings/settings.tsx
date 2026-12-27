// Purpose: Present every settings command and navigation shortcut in one scoped modal.
// Pattern: Stateful settings surface with explicit per-page saves.
// Usage: The sidebar gear and composer commands open the same Settings component.
// Related: webui/src/pages/workspace/ui/settings/model-form.tsx, webui/src/pages/workspace/ui/settings/execution-settings.tsx.

import { AlertDialog } from '@astryxdesign/core/AlertDialog';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { useMediaQuery } from '@astryxdesign/core/hooks';
import { HStack, Layout, LayoutContent, LayoutPanel, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { lazy, Suspense, useCallback, useEffect, useState } from 'react';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import type { WorkspaceState } from '@/pages/workspace/model/types';
import { useComposerSession } from '@/pages/workspace/model/use-composer-session';
import { ExecutionSettings } from '@/pages/workspace/ui/settings/execution-settings';
import { GeneralSettings } from '@/pages/workspace/ui/settings/general-settings';
import { ModelForm } from '@/pages/workspace/ui/settings/model-form';
import { SettingsFooter } from '@/pages/workspace/ui/settings/settings-actions';
import { SettingsNavigation } from '@/pages/workspace/ui/settings/settings-navigation';
import { useLocale } from '@/shared/i18n';

const MCPSettings = lazy(() => import('@/pages/workspace/ui/settings/mcp-settings'));
export default function Settings({
  settings,
  onCreated,
}: {
  onCreated: (next: Target) => void;
  settings: NonNullable<WorkspaceState['settings']>;
}) {
  const t = useLocale();
  const compact = useMediaQuery('(max-width: 900px)');
  const fullscreen = useMediaQuery('(max-width: 640px), (max-height: 540px)');
  const [showMCP, setShowMCP] = useState(settings.tab === 'mcp');
  const [tab, setTab] = useState(settings.tab),
    [dirty, setDirty] = useState(false),
    [discard, setDiscard] = useState(false);
  const [footer, setFooter] = useState<HTMLElement | null>(null);
  const [busy, setBusy] = useState(false);
  const [modelBusy, setModelBusy] = useState(false);
  const [executionDirty, setExecutionDirty] = useState(false);
  const [mcpDirty, setMCPDirty] = useState(false);
  const unsaved = dirty || executionDirty || mcpDirty;
  const target = settings.target;
  const select = (next: typeof tab) => {
    if (next === 'mcp') setShowMCP(true);
    setTab(next);
  };
  const prepareSession = useComposerSession(target, (next) => {
    useWorkspaceStore.getState().set({ settings: { tab: 'execution', target: next } });
    onCreated(next);
  });
  const onSaved = useCallback(() => {
    if (!executionDirty && !mcpDirty) useWorkspaceStore.getState().set({ settings: null });
  }, [executionDirty, mcpDirty]);
  const onDirty = useCallback((value: boolean) => setDirty(value), []);
  useEffect(() => {
    if (!unsaved) return;
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
    };
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [unsaved]);
  const close = () => {
    if (busy || modelBusy) return;
    if (unsaved) setDiscard(true);
    else useWorkspaceStore.getState().set({ settings: null });
  };
  return (
    <>
      <Dialog
        isOpen
        onOpenChange={(open) => {
          if (!open) close();
        }}
        width={1040}
        maxHeight={fullscreen ? '100dvh' : 'min(90dvh, 54rem)'}
        variant={fullscreen ? 'fullscreen' : 'standard'}
        purpose="form"
      >
        <SettingsFooter value={footer}>
          <Layout
            data-slot={fullscreen ? undefined : 'settings-shell'}
            footer={<HStack ref={setFooter} data-slot="settings-footer" justify="end" />}
            header={
              <VStack gap={0}>
                <DialogHeader
                  title={t('settings')}
                  hasDivider={!compact}
                  onOpenChange={() => close()}
                />
                {compact && (
                  <VStack paddingInline={4} paddingBlockEnd={3}>
                    <SettingsNavigation compact tab={tab} onChange={select} />
                  </VStack>
                )}
              </VStack>
            }
            start={
              compact ? undefined : (
                <LayoutPanel width={206} padding={3} hasDivider>
                  <SettingsNavigation tab={tab} onChange={select} />
                </LayoutPanel>
              )
            }
            content={
              <LayoutContent padding={0}>
                <ModelForm
                  active={tab === 'model'}
                  onDirty={onDirty}
                  onBusy={setModelBusy}
                  onSaved={onSaved}
                />
                {tab === 'general' && <GeneralSettings />}
                {showMCP && (
                  <Suspense fallback={tab === 'mcp' ? <Text>{t('loading')}</Text> : null}>
                    <MCPSettings
                      key={target.workspace}
                      workspace={target.workspace}
                      active={tab === 'mcp'}
                      onDirty={setMCPDirty}
                    />
                  </Suspense>
                )}
                <ExecutionSettings
                  prepareSession={prepareSession}
                  target={target}
                  active={tab === 'execution'}
                  onBusy={setBusy}
                  onDirty={setExecutionDirty}
                />
              </LayoutContent>
            }
          />
        </SettingsFooter>
      </Dialog>
      {discard && (
        <AlertDialog
          isOpen={discard}
          onOpenChange={setDiscard}
          title={t('dirty')}
          description={t(executionDirty || mcpDirty ? 'error_draft_changed' : 'unsavedModel')}
          cancelLabel={t('keepEditing')}
          actionLabel={t('discard')}
          isActionLoading={busy || modelBusy}
          onAction={() => {
            if (!busy && !modelBusy) useWorkspaceStore.getState().set({ settings: null });
          }}
        />
      )}
    </>
  );
}
