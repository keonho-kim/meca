// Purpose: Pair the workspace prompt with recent request previews.
// Pattern: Workspace-aware empty state that leaves actions to the tabs and composer.
// Usage: Chat and the session-free workspace share this landing state.
// Related: webui/src/pages/workspace/model/composer/commands.ts, webui/src/app/styles/workspace-theme.ts.
import { Heading } from '@astryxdesign/core/Heading';
import { useMediaQuery } from '@astryxdesign/core/hooks';
import { Icon } from '@astryxdesign/core/Icon';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { Terminal } from 'lucide-react';
import type { Target } from '@/pages/workspace/model/store';
import { RecentChats } from '@/pages/workspace/ui/navigation/recent-chats';
import { useLocale } from '@/shared/i18n';

export function EmptyChat({
  workspace,
  navigate,
}: {
  workspace?: string;
  navigate?: (next: Target) => void;
}) {
  const t = useLocale();
  const short = useMediaQuery('(max-height: 560px)');
  return (
    <VStack data-slot="launch-title" gap={short ? 2 : 4}>
      {!short && (
        <HStack align="center" gap={3}>
          <HStack gap={2} align="center">
            <Icon icon={Terminal} color="accent" />
            <Text data-slot="launch-brand" type="label" weight="semibold">
              MECA / The Coding Agent
            </Text>
          </HStack>
          <HStack data-slot="launch-rule" />
        </HStack>
      )}
      <Heading level={2} data-slot="task-title" type="display-2" textWrap="balance">
        {t('emptyTitle')}
      </Heading>
      {workspace === '' && (
        <Text color="secondary" textWrap="pretty">
          {t('selectWorkspace')}
        </Text>
      )}
      {workspace && navigate && !short && <RecentChats workspace={workspace} navigate={navigate} />}
    </VStack>
  );
}
