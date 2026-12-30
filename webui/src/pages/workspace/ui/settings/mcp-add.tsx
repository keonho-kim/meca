// Purpose: Keep server discovery and JSON import separate from live connections.
// Pattern: Transport picker and registry results sharing one explicit selection.
// Usage: MCPSettings passes a selected definition to the editable form.
// Related: webui/src/pages/workspace/model/settings/mcp.ts, webui/src/pages/workspace/ui/settings/mcp-settings.tsx.
import { Button } from '@astryxdesign/core/Button';
import { HStack } from '@astryxdesign/core/Layout';
import { List, ListItem } from '@astryxdesign/core/List';
import { TextArea } from '@astryxdesign/core/TextArea';
import { TextInput } from '@astryxdesign/core/TextInput';
import { useState } from 'react';
import { blank, type Server, serverList } from '@/pages/workspace/model/settings/mcp';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { useLocale } from '@/shared/i18n';

export function MCPAdd({
  busy,
  matches,
  query,
  setQuery,
  search,
  select,
}: {
  busy: boolean;
  matches: Server[];
  query: string;
  setQuery: (value: string) => void;
  search: () => void;
  select: (value: Server) => void;
}) {
  const t = useLocale();
  const [source, setSource] = useState('');
  const [invalid, setInvalid] = useState(false);
  return (
    <>
      <HStack gap={2} wrap="wrap">
        <Button isDisabled={busy} label="Streamable HTTP" onClick={() => select(blank)} />
        <Button
          isDisabled={busy}
          label="STDIO"
          onClick={() => select({ ...blank, transport: 'stdio' })}
        />
      </HStack>
      <PanelHeading title={t('mcpRegistry')} />
      <TextInput isLabelHidden label={t('mcpRegistry')} value={query} onChange={setQuery} />
      <Button label={t('search')} isDisabled={busy} onClick={search} />
      <List>
        {matches.map((s) => (
          <ListItem
            key={s.name + s.target}
            label={s.name}
            description={s.target}
            onClick={() => select(s)}
          />
        ))}
      </List>
      <PanelHeading title={t('mcpImport')} />
      <TextArea
        isLabelHidden
        label={t('mcpImport')}
        value={source}
        onChange={(value) => {
          setInvalid(false);
          setSource(value);
        }}
        status={invalid ? { type: 'error', message: t('invalidMCP') } : undefined}
      />
      <Button
        label={t('mcpImport')}
        isDisabled={busy || !source.trim()}
        onClick={() => {
          try {
            const s = serverList(`[${source}]`)[0];
            if (!s) throw new Error();
            select({ ...s, revision: undefined, hasSecret: false });
          } catch {
            setInvalid(true);
          }
        }}
      />
    </>
  );
}
