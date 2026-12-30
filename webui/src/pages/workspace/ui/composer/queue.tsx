// Purpose: Present virtualized follow-ups and bind dispatch prevention to the selected editor.
// Pattern: Queue presentation controller with an independently mounted form.
// Usage: Composer displays pending requests while the process-owned task continues.
// Related: webui/src/pages/workspace/ui/composer/queue-editor.tsx, webui/src/pages/workspace/model/composer/followups.ts.

import { Button } from '@astryxdesign/core/Button';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { ListItem } from '@astryxdesign/core/List';
import { Text } from '@astryxdesign/core/Text';
import { SquarePen } from 'lucide-react';
import { memo, useEffect, useState } from 'react';
import { queueEditing, resumeQueue } from '@/pages/workspace/model/composer/followups';
import { type Target, targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';
import { QueueEditor } from '@/pages/workspace/ui/composer/queue-editor';
import { FocusedList } from '@/pages/workspace/ui/focused-list';
import { useLocale } from '@/shared/i18n';
export const Queue = memo(function Queue({ target }: { target: Target }) {
  const t = useLocale(),
    entries = useWorkspaceStore((s) => s.queues[targetKey(target)]);
  const [editing, setEditing] = useState<string | null>(null);
  const entry = entries?.find((value) => value.id === editing);
  const editedID = entry?.id;
  const paused = useWorkspaceStore((s) => s.pausedQueues[targetKey(target)]);
  useEffect(() => {
    if (editing && !entry) setEditing(null);
  }, [editing, entry]);
  useEffect(() => {
    queueEditing(target, !!editedID);
    return () => queueEditing(target, false);
  }, [target, editedID]);
  if (!entries?.length) return null;
  return (
    <VStack role="region" aria-label={t('queueTitle')} gap={4}>
      <HStack gap={2}>
        {paused && (
          <Button label={t('queueResume')} size="sm" onClick={() => resumeQueue(target)} />
        )}
        <Text>{t('queueCaption', { count: entries.length })}</Text>
        <Text type="supporting" color="secondary">
          {t('browserQueue')}
        </Text>
      </HStack>
      <FocusedList items={entries} estimate={64} pinned={editedID} maxHeight="24vh">
        {(value, row) => (
          <ListItem
            {...row}
            label={
              <Text maxLines={2} hasTruncateTooltip>
                {value.text.slice(0, 256) || `${t('attachedImages')} (${value.files.length})`}
                {value.text.length > 256 ? '…' : ''}
              </Text>
            }
            endContent={
              <HStack gap={1}>
                <IconButton
                  onClick={() => {
                    queueEditing(target, true);
                    setEditing(value.id);
                  }}
                  label={t('edit')}
                  variant="ghost"
                  icon={<Icon icon={SquarePen} size="sm" />}
                />
                <IconButton
                  onClick={() => useWorkspaceStore.getState().removeQueue(target, value.id)}
                  label={t('remove')}
                  variant="ghost"
                  icon={<Icon icon={'close'} size="sm" />}
                />
              </HStack>
            }
          />
        )}
      </FocusedList>
      {entry && (
        <QueueEditor key={entry.id} target={target} entry={entry} close={() => setEditing(null)} />
      )}
    </VStack>
  );
});
