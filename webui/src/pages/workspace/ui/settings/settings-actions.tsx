// Purpose: Keep the active settings page's actions in the dialog's bottom-right footer.
// Pattern: Shared layout slot with page-owned submission and validation.
// Usage: Settings provides the target. Each editable page renders one SettingsActions.
// Related: webui/src/pages/workspace/ui/settings/settings.tsx.
import { Button } from '@astryxdesign/core/Button';
import { HStack } from '@astryxdesign/core/Layout';
import { createContext, type ReactNode, useContext } from 'react';
import { createPortal } from 'react-dom';
import { useLocale } from '@/shared/i18n';

export const SettingsFooter = createContext<HTMLElement | null>(null);

export function SettingsActions({
  children,
  busy,
  disabled,
  onSave,
}: {
  children?: ReactNode;
  busy: boolean;
  disabled?: boolean;
  onSave: () => void;
}) {
  const target = useContext(SettingsFooter);
  const t = useLocale();
  if (!target) return null;
  return createPortal(
    <HStack padding={4} gap={3} justify="end" wrap="wrap" width="100%">
      {children}
      <Button
        label={t('save')}
        data-slot="settings-action"
        variant="primary"
        isLoading={busy}
        isDisabled={busy || disabled}
        onClick={onSave}
      />
    </HStack>,
    target
  );
}
