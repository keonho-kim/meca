// Purpose: Keep selected file references visible and removable in the current draft.
// Pattern: Stateless projection of reference selection.
// Usage: The composer renders this row only for drafts with pinned paths.
// Related: webui/src/pages/workspace/model/files/file-references.ts.
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { HStack } from '@astryxdesign/core/Layout';
import { reportError } from '@/entities/server-session';
import { selectReference } from '@/pages/workspace/model/files/file-references';
import type { Target } from '@/pages/workspace/model/store';
import { useLocale } from '@/shared/i18n';
import { ReferenceToken } from '@/shared/ui/reference-token';

export function ComposerReferences({ target, paths }: { target: Target; paths: string[] }) {
  const t = useLocale();
  return (
    <HStack gap={2} wrap="wrap">
      {paths.map((path) => (
        <HStack key={path} gap={0} maxWidth="100%">
          <ReferenceToken value={path} />
          <IconButton
            size="sm"
            variant="ghost"
            label={`${t('removeReference')} · ${path}`}
            icon={<Icon icon="close" />}
            onClick={() => {
              void selectReference(target, path, false).catch(reportError);
            }}
          />
        </HStack>
      ))}
    </HStack>
  );
}
