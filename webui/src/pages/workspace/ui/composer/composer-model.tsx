// Purpose: Identify the model at the point of submission, with a direct link to settings.
// Pattern: Presentational control over the composer's existing model query.
// Usage: Kept next to the attachment menu even in narrow layouts.
// Related: webui/src/pages/workspace/ui/composer/composer.tsx.
import { Button } from '@astryxdesign/core/Button';
import { Icon } from '@astryxdesign/core/Icon';
import { Text } from '@astryxdesign/core/Text';
import { ChevronDown, Cpu } from 'lucide-react';
import { settings } from '@/pages/workspace/model/composer/commands';
import type { Target } from '@/pages/workspace/model/store';
import { useLocale } from '@/shared/i18n';

export function ComposerModel({
  target,
  model,
  disabled,
}: {
  target: Target;
  model?: string;
  disabled: boolean;
}) {
  const t = useLocale();
  return (
    <Button
      label={model ? `${t('model')} · ${model}` : t('commandModel')}
      variant="ghost"
      size="sm"
      data-action="model-pick"
      isDisabled={disabled}
      icon={<Icon icon={Cpu} size="xsm" />}
      endContent={<Icon icon={ChevronDown} size="xsm" />}
      onClick={() => settings('model', target)}
    >
      <Text type="supporting" weight="medium" maxLines={1}>
        {model || t('model')}
      </Text>
    </Button>
  );
}
