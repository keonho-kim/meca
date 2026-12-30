// Purpose: Keep unsaved-change confirmations consistent across files, navigation and settings.
// Pattern: Controlled confirmation with caller-owned discard effects.
// Usage: Mount only while a transition is pending.
// Related: webui/src/pages/workspace/ui/workspace-page.tsx, webui/src/pages/workspace/ui/files/files.tsx.
import { AlertDialog } from '@astryxdesign/core/AlertDialog';
import { useLocale } from '@/shared/i18n';

export function DiscardDialog({
  description = 'unsavedFile',
  busy,
  onCancel,
  onDiscard,
}: {
  description?: 'unsavedFile' | 'unsavedModel' | 'error_draft_changed';
  busy?: boolean;
  onCancel: () => void;
  onDiscard: () => void;
}) {
  const t = useLocale();
  return (
    <AlertDialog
      isOpen
      title={t('dirty')}
      description={t(description)}
      cancelLabel={t('keepEditing')}
      actionLabel={t('discard')}
      isActionLoading={busy}
      onOpenChange={(open) => {
        if (!open) onCancel();
      }}
      onAction={onDiscard}
    />
  );
}
