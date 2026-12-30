// Purpose: Expose the follow-up queue action during active requests.
// Pattern: Application action composition over controlled native operations.
// Usage: Composer supplies ChatComposer footer and send-action slots.
// Related: webui/src/pages/workspace/ui/composer/composer.tsx, webui/src/pages/workspace/model/composer/execution.ts.

import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { Tooltip } from '@astryxdesign/core/Tooltip';
import { ListOrdered } from 'lucide-react';
import { useLocale } from '@/shared/i18n';

export function ComposerQueueAction({
  disabled,
  submit,
}: {
  disabled: boolean;
  submit: (reserve?: boolean) => Promise<void>;
}) {
  const t = useLocale();
  return (
    <Tooltip content={t('queue')}>
      <IconButton
        label={t('queue')}
        variant="ghost"
        icon={<Icon icon={ListOrdered} />}
        isDisabled={disabled}
        onClick={() => submit(true)}
      />
    </Tooltip>
  );
}
