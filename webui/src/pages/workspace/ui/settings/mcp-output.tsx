// Purpose: Present the original MCP JSON without decoding or mounting large strings.
// Pattern: Local page cursor over the current result.
// Usage: MCPSettings mounts this reader for a completed inspection.
// Related: webui/src/pages/workspace/model/settings/mcp.ts, webui/src/pages/workspace/ui/settings/mcp-settings.tsx.
import { Button } from '@astryxdesign/core/Button';
import { HStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { TextArea } from '@astryxdesign/core/TextArea';
import { useState } from 'react';
import { resultPage } from '@/pages/workspace/model/settings/mcp';
import { useLocale } from '@/shared/i18n';

export function MCPOutput({ raw }: { raw: string }) {
  const t = useLocale();
  const [index, setIndex] = useState(0);
  const { text, count } = resultPage(raw, index);
  return (
    <>
      {count > 1 && (
        <HStack align="center" gap={3} role="group" aria-label={t('contentPages')}>
          <Button
            label={t('pagePrevious')}
            isDisabled={index === 0}
            onClick={() => setIndex(index - 1)}
          />
          <Text>
            {index + 1} / {count}
          </Text>
          <Button
            label={t('pageNext')}
            isDisabled={index + 1 === count}
            onClick={() => setIndex(index + 1)}
          />
        </HStack>
      )}
      <TextArea key={index} label="MCP · JSON" value={text} isReadOnly />
    </>
  );
}
