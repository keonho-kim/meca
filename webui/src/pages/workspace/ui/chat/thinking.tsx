// Purpose: Present expandable reasoning in streaming and saved conversations.
// Pattern: Shared Astryx content composition.
// Usage: HistoryRow composes streamed and durable reasoning with the same hierarchy.
// Related: webui/src/shared/ui/markdown/index.tsx, webui/src/app/styles/theme.ts.
import { Collapsible } from '@astryxdesign/core/Collapsible';
import { Text } from '@astryxdesign/core/Text';
import { memo, type ReactNode, useState } from 'react';
import { useLocale } from '@/shared/i18n';
import { MarkdownText } from '@/shared/ui/markdown';

export const Thinking = memo(function Thinking({
  text,
  streaming = false,
  children,
}: {
  text: string;
  streaming?: boolean;
  children?: ReactNode;
}) {
  const t = useLocale();
  const [open, setOpen] = useState(true);
  return (
    <Collapsible
      data-testid="thinking"
      data-tone="thinking"
      isOpen={open}
      onOpenChange={setOpen}
      trigger={
        <Text type="supporting" color="secondary">
          {t('thinkingLabel')}
        </Text>
      }
    >
      {open && (children ?? <MarkdownText text={text} streaming={streaming} tone="thinking" />)}
    </Collapsible>
  );
});
