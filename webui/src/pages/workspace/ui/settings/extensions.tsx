// Purpose: Offer optional tools after the app opens and keep installation in settings.
// Pattern: One capability panel with query-owned inventory and explicit user actions.
// Usage: Only a native session mounts the welcome dialog or the settings panel.
// Related: webui/src/pages/workspace/api/extensions.ts, internal/desktop/shell/preferences.go.

import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { CheckboxInput } from '@astryxdesign/core/CheckboxInput';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { HStack, Layout, LayoutContent, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { useIsMutating, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useRef, useState } from 'react';
import { type ExtensionAction, extensions } from '@/pages/workspace/api/extensions';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { MonitorPreference } from '@/pages/workspace/ui/settings/monitor-preference';
import { VMSetup } from '@/pages/workspace/ui/settings/vm-setup';
import { useLocale } from '@/shared/i18n';

const inventory = ['native', 'extensions'] as const;
const welcome = ['native', 'offer'] as const;
const states = {
  installed: 'extInstalled',
  missing: 'extMissing',
  permission: 'extPermission',
  disabled: 'extDisabled',
  dependencies: 'extDependencies',
  unavailable: 'extUnavailable',
} as const;

export function ExtensionWelcome() {
  const t = useLocale();
  const cache = useQueryClient();
  const [tutorial, setTutorial] = useState(false);
  const { data } = useQuery({
    queryKey: welcome,
    queryFn: () => extensions({ action: 'welcome' }),
    staleTime: Infinity,
    retry: false,
    refetchOnWindowFocus: false,
  });
  if (!data?.offer) return null;
  const close = () => cache.setQueryData(welcome, { ...data, offer: false });
  const dismiss = (open: boolean) => {
    if (!open) close();
  };
  return (
    <Dialog isOpen onOpenChange={dismiss} width="min(32rem,96vw)" maxHeight="92dvh" purpose="form">
      <Layout
        header={
          <DialogHeader
            title={tutorial ? t('extensions') : t('extChoose')}
            onOpenChange={dismiss}
          />
        }
        content={
          <LayoutContent padding={4}>
            <Extensions offer={{ close, tutorial, startTutorial: () => setTutorial(true) }} />
          </LayoutContent>
        }
      />
    </Dialog>
  );
}

type Offer = { close: () => void; tutorial: boolean; startTutorial: () => void };

export function Extensions({ offer }: { offer?: Offer }) {
  const { close, tutorial } = offer ?? {};
  const t = useLocale();
  const cache = useQueryClient();
  const [selected, setSelected] = useState<string[]>([]);
  const approval = useRef<string | undefined>(undefined);
  const busy = useIsMutating({ mutationKey: inventory }) > 0;
  const status = useQuery({
    queryKey: inventory,
    queryFn: ({ signal }) => extensions({ action: 'status' }, signal),
    retry: false,
    staleTime: Infinity,
    refetchOnMount: 'always',
    refetchOnWindowFocus: false,
    enabled: !busy,
  });
  const operation = useMutation({
    mutationKey: inventory,
    networkMode: 'always',
    gcTime: 0,
    mutationFn: (action: ExtensionAction) => {
      const key = approval.current;
      approval.current = undefined;
      return extensions(action, undefined, key);
    },
    retry: false,
    onSuccess: async (result, action) => {
      await cache.cancelQueries({ queryKey: inventory });
      cache.setQueryData(inventory, result);
      if (action.action === 'install' && !result.busy) {
        setSelected(result.failed ?? []);
        if (result.vm && !status.data?.vm && !result.failed?.length) offer?.startTutorial();
      }
    },
  });
  const data = status.data;
  const refresh = () => {
    operation.reset();
    void status.refetch();
  };
  const failed = data?.failed ?? [];
  const loading = busy || status.isFetching;
  const items = data?.items ?? [];
  const permission = !tutorial && items.some((item) => item.state === 'permission');
  const guide =
    !tutorial &&
    (permission || data?.screenPermission) &&
    !items.some((item) => item.experimental && failed.includes(item.id));
  const selectable = (item: (typeof items)[number]) =>
    item.state === 'missing' || item.state === 'unavailable' || failed.includes(item.id);
  const canAdd = !tutorial && items.some(selectable);
  const required = new Set<string>();
  for (let i = items.length - 1; i >= 0; i--) {
    const item = items[i];
    if (item?.requires && (selected.includes(item.id) || required.has(item.id)))
      required.add(item.requires);
  }
  const choices = items
    .filter((item) => selectable(item) && (selected.includes(item.id) || required.has(item.id)))
    .map((item) => item.id);
  return (
    <VStack data-slot={close ? undefined : 'settings-page'} gap={4}>
      {!close && <PanelHeading title={t('extensions')} />}
      {!close && <MonitorPreference />}
      {!tutorial && <Text color="secondary">{t(close ? 'extWelcome' : 'extSettings')}</Text>}
      {status.isPending && <Text role="status">{t('loading')}</Text>}
      {!tutorial &&
        data &&
        items.map((item) => {
          const { id: name, state } = item;
          const label = item.experimental ? `${item.label} · ${t('extExperimental')}` : item.label;
          const retry = failed.includes(name);
          const description = t(item.description);
          const hint = t(retry ? 'extFailed' : states[state]);
          return (
            <VStack key={name} gap={2}>
              <HStack align="center" gap={2} justify="between" wrap="wrap">
                {selectable(item) ? (
                  <CheckboxInput
                    label={label}
                    description={description}
                    value={choices.includes(name)}
                    isDisabled={loading || required.has(name)}
                    onChange={(checked) =>
                      setSelected((prev) =>
                        checked ? [...prev, name] : prev.filter((k) => k !== name)
                      )
                    }
                  />
                ) : (
                  <VStack gap={1}>
                    <Text weight="semibold">{label}</Text>
                    <Text type="supporting" color="secondary">
                      {description}
                    </Text>
                  </VStack>
                )}
                {!retry && (!close || state !== 'missing') && (
                  <Text type="supporting" color={state === 'installed' ? 'accent' : 'secondary'}>
                    {hint}
                  </Text>
                )}
              </HStack>
              {retry && <Banner status="error" title={hint} />}
            </VStack>
          );
        })}
      {data?.vm && (
        <VMSetup
          key={data.vm.phase}
          vm={data.vm}
          busy={loading}
          refresh={refresh}
          onStep={(step, key) => {
            approval.current = key;
            operation.mutate({ action: 'vm', step });
          }}
        />
      )}
      {guide && (
        <Banner
          status="info"
          title={t(permission ? 'extAccessTitle' : 'extScreenTitle')}
          description={t(permission ? 'extAccessBody' : 'extScreenBody')}
        />
      )}
      {(operation.isError || status.isError) && <Banner status="error" title={t('extError')} />}
      {data?.busy && <Text role="status">{t('extBusy')}</Text>}
      {busy && (
        <Text role="status">
          {t(operation.variables?.action === 'install' ? 'extInstalling' : 'loading')}
        </Text>
      )}
      <HStack align="center" justify="end" wrap="wrap" gap={2}>
        {close && (
          <Button
            label={t(canAdd || permission ? 'extLater' : 'close')}
            variant="ghost"
            onClick={close}
          />
        )}
        {(!close || guide || operation.isError || status.isError || data?.busy) && (
          <Button label={t('retry')} variant="ghost" isDisabled={loading} onClick={refresh} />
        )}
        {guide && (
          <Button
            label={t('extOpenSettings')}
            isDisabled={loading}
            onClick={() => operation.mutate({ action: 'guide' })}
          />
        )}
        {canAdd && (
          <Button
            variant="primary"
            label={t('extInstall')}
            isDisabled={loading || !choices.length}
            onClick={() => operation.mutate({ action: 'install', names: choices })}
          />
        )}
      </HStack>
    </VStack>
  );
}
