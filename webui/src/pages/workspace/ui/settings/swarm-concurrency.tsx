// Purpose: Edit the global Swarm session limit with keyboard and touch controls.
// Pattern: Controlled quantity field with accessible increment and decrement buttons.
// Usage: The execution settings tab supplies the saved value and persistence callback.
// Related: webui/src/pages/workspace/ui/settings/settings.tsx, internal/config/settings.go.
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { NumberInput } from '@astryxdesign/core/NumberInput';
import { Text } from '@astryxdesign/core/Text';
import { Minus, Plus } from 'lucide-react';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { useLocale } from '@/shared/i18n';

export function SwarmConcurrency({
  value,
  disabled,
  onChange,
  onInvalid,
  onEditing,
}: {
  value: number;
  disabled: boolean;
  onChange: (value: number) => void;
  onInvalid: (invalid: boolean) => void;
  onEditing: (editing: boolean) => void;
}) {
  const t = useLocale();
  return (
    <VStack gap={3}>
      <PanelHeading title={t('swarmConcurrency')} />
      <Text type="supporting" color="secondary">
        {t('swarmConcurrencyHelp')}
      </Text>
      <HStack gap={2} align="center">
        <IconButton
          label={t('swarmDecrease')}
          icon={<Icon icon={Minus} />}
          isDisabled={disabled || value <= 1}
          onClick={() => onChange(value - 1)}
        />
        <NumberInput
          label={t('swarmConcurrency')}
          isLabelHidden
          width={80}
          min={1}
          max={16}
          step={1}
          value={value}
          onChange={onChange}
          onFocus={() => onEditing(true)}
          onBlur={() => onEditing(false)}
          isDisabled={disabled}
          isIntegerOnly
          isWheelEnabled={false}
          onEntryErrorChange={(issue) => onInvalid(!!issue)}
        />
        <IconButton
          label={t('swarmIncrease')}
          icon={<Icon icon={Plus} />}
          isDisabled={disabled || value >= 16}
          onClick={() => onChange(value + 1)}
        />
      </HStack>
    </VStack>
  );
}
