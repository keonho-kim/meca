// Purpose: Announce active compaction and tool preparation without moving the chat.
// Pattern: Narrow subscription over the active task.
// Usage: The message window positions this non-modal status outside the scroller.
// Related: webui/src/pages/workspace/model/stream/task-phase.ts, webui/src/app/styles/content.css.
import { HStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { currentPhase } from '@/pages/workspace/model/stream/task-phase';
import { activeTask } from '@/pages/workspace/model/stream/task-state';
import { useLocale } from '@/shared/i18n';

export function WorkIndicator({ target }: { target: Target }) {
  const t = useLocale();
  const phase = useWorkspaceStore((s) => currentPhase(activeTask(target, s.tasks)));
  return (
    <HStack role="status" aria-atomic="true" data-slot="work-indicator" data-phase={phase} gap={2}>
      {phase && (
        <>
          <Text type="code" aria-hidden="true" data-slot="phase-art">
            {phase === 'compacting' ? '[===] >> [=]' : '>_'}
          </Text>
          <Text type="label">{t(phase)}</Text>
          <Text type="code" aria-hidden="true" data-slot="phase-dots">
            ...
          </Text>
        </>
      )}
    </HStack>
  );
}
