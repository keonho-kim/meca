// Purpose: Display the selected agent's live screen and its last observed action.
// Pattern: Lazy local viewer, with no input forwarding or animation on the agent's surface.
// Usage: Mounted by the workspace toolbar for the current running conversation.
// Related: webui/src/pages/workspace/api/views.ts, webui/src/app/styles/content.css.
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { Icon } from '@astryxdesign/core/Icon';
import { HStack, Layout, LayoutContent, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { ToggleButton } from '@astryxdesign/core/ToggleButton';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { AppWindow, Globe, MousePointer2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { type AgentView, capture, type Frame, screens } from '@/pages/workspace/api/views';
import type { Target } from '@/pages/workspace/model/store';
import { useLocale } from '@/shared/i18n';

function Preview({ target, view }: { target: Target; view: AgentView }) {
  const t = useLocale();
  const cache = useQueryClient();
  const queryKey = ['view', target.workspace, target.session, view.id];
  const { data, isError } = useQuery({
    queryKey,
    queryFn: ({ signal }) =>
      capture(target, view.id, cache.getQueryData<Frame | null>(queryKey), signal),
    retry: false,
    gcTime: 0,
    refetchInterval: (q) =>
      q.state.status === 'error' ? 3000 : 650 * (1 + (q.state.data?.unchanged ?? 0)),
    refetchIntervalInBackground: false,
  });
  const [src, setSrc] = useState('');
  const [size, setSize] = useState({ width: 0, height: 0 });
  const png = data?.png;
  useEffect(() => {
    if (!png) return;
    const url = URL.createObjectURL(png);
    setSrc(url);
    return () => URL.revokeObjectURL(url);
  }, [png]);
  if (isError || !src)
    return <Text role="status">{t(isError ? 'unavailableView' : 'loading')}</Text>;
  const x = (data?.point?.[0] ?? -1) / size.width;
  const y = (data?.point?.[1] ?? -1) / size.height;
  return (
    <figure data-slot="agent-screen">
      <img
        alt={view.name}
        src={src}
        draggable={false}
        onLoad={(e) => {
          const { naturalWidth: width, naturalHeight: height } = e.currentTarget;
          setSize((old) =>
            old.width === width && old.height === height ? old : { width, height }
          );
        }}
      />
      {x >= 0 && y >= 0 && x <= 1 && y <= 1 && (
        <HStack
          aria-hidden="true"
          data-slot="agent-offset"
          width={`${x * 100}%`}
          height={`${y * 100}%`}
          gap={0}
        >
          <HStack data-slot="agent-pointer" data-left={x > 0.65} data-top={y > 0.78} gap={0}>
            <Icon icon={MousePointer2} />
            <Text type="label">{view.name}</Text>
          </HStack>
        </HStack>
      )}
    </figure>
  );
}
export default function LiveViews({ target, close }: { target: Target; close: () => void }) {
  const t = useLocale();
  const [selected, setSelected] = useState('');
  const { data, isError } = useQuery({
    queryKey: ['screens', target.workspace, target.session],
    queryFn: ({ signal }) => screens(target, signal),
    retry: false,
    gcTime: 0,
    refetchInterval: 1500,
    refetchIntervalInBackground: false,
  });
  const current = data?.find((v) => v.id === selected) ?? data?.[0];
  const dismiss = (open: boolean) => {
    if (!open) close();
  };
  return (
    <Dialog isOpen onOpenChange={dismiss} width="min(68rem,96vw)" maxHeight="92dvh">
      <Layout
        header={<DialogHeader title={t('liveViews')} onOpenChange={dismiss} />}
        content={
          <LayoutContent padding={3}>
            <VStack gap={3}>
              {current && !isError ? (
                <>
                  <HStack gap={2} wrap="wrap">
                    {data?.map((v) => (
                      <ToggleButton
                        key={v.id}
                        size="sm"
                        label={`${v.name} · ${t(v.kind === 'browser' ? 'browserView' : 'desktopView')}`}
                        icon={<Icon icon={v.kind === 'browser' ? Globe : AppWindow} />}
                        isPressed={v === current}
                        onPressedChange={() => setSelected(v.id)}
                      />
                    ))}
                  </HStack>
                  <Preview key={current.id} view={current} target={target} />
                </>
              ) : (
                <Text role="status">
                  {t(isError ? 'unavailableView' : data ? 'waitingViews' : 'loading')}
                </Text>
              )}
            </VStack>
          </LayoutContent>
        }
      />
    </Dialog>
  );
}
