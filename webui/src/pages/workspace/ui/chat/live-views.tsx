// Purpose: Display the selected agent's live screen and its last observed action.
// Pattern: Lazy local viewer, with no input forwarding or animation on the agent's surface.
// Usage: Mounted by the workspace toolbar for the current running conversation.
// Related: webui/src/entities/agent-screen/api/views.ts, webui/src/app/styles/content.css.
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { Icon } from '@astryxdesign/core/Icon';
import { HStack, Layout, LayoutContent, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { ToggleButton } from '@astryxdesign/core/ToggleButton';
import { useQuery } from '@tanstack/react-query';
import { AppWindow, Globe } from 'lucide-react';
import { useState } from 'react';
import { Preview, screens } from '@/entities/agent-screen';
import type { Target } from '@/pages/workspace/model/store';
import { useLocale } from '@/shared/i18n';

export default function LiveViews({ target, close }: { target: Target; close: () => void }) {
  const t = useLocale();
  const [selected, setSelected] = useState('');
  const { data: list, isError } = useQuery({
    queryKey: ['screens', target.workspace, target.session],
    queryFn: ({ signal }) => screens(target, signal),
    retry: false,
    gcTime: 0,
    refetchInterval: 1500,
    refetchIntervalInBackground: false,
  });
  const data = list?.views;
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
