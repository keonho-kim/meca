// Purpose: Keep transport-specific MCP fields, authentication and permissions together.
// Pattern: Controlled editor over a workspace-scoped draft.
// Usage: MCPSettings owns the save, cancellation and secret lifetime.
// Related: webui/src/pages/workspace/ui/settings/mcp-settings.tsx, webui/src/pages/workspace/ui/settings/mcp-arguments.tsx.
import { Grid } from '@astryxdesign/core/Grid';
import { VStack } from '@astryxdesign/core/Layout';
import { Selector } from '@astryxdesign/core/Selector';
import { Switch } from '@astryxdesign/core/Switch';
import { Text } from '@astryxdesign/core/Text';
import { TextInput } from '@astryxdesign/core/TextInput';
import type { ArgumentsDraft, Server } from '@/pages/workspace/model/settings/mcp';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { MCPArguments } from '@/pages/workspace/ui/settings/mcp-arguments';
import { useLocale } from '@/shared/i18n';

export function MCPFields({
  form,
  patch,
  args,
  setArgs,
  secret,
  setSecret,
  clear,
  setClear,
  busy,
}: {
  form: Server;
  patch: (value: Partial<Server>) => void;
  args: ArgumentsDraft;
  setArgs: (args: ArgumentsDraft) => void;
  secret: string;
  setSecret: (secret: string) => void;
  clear: boolean;
  setClear: (clear: boolean) => void;
  busy: boolean;
}) {
  const t = useLocale();
  return (
    <VStack gap={4}>
      <Text type="supporting" color="secondary">
        {t('mcpTrust')}
      </Text>
      <Grid columns={{ minWidth: 200, max: 2 }} gap={4}>
        <TextInput
          label={t('mcpName')}
          value={form.name}
          onChange={(name) => patch({ name })}
          isDisabled={busy || !!form.revision}
        />
        <Selector
          label={t('mcpScope')}
          options={[
            { value: 'project', label: t('mcpProject') },
            { value: 'global', label: t('mcpGlobal') },
          ]}
          value={form.scope}
          isDisabled={busy || !!form.revision}
          onChange={(scope) => patch({ scope })}
        />
      </Grid>
      <TextInput
        label={form.transport === 'http' ? 'URL' : t('mcpCommand')}
        value={form.target}
        isDisabled={busy}
        onChange={(target) => patch({ target })}
      />
      {form.transport === 'stdio' && (
        <>
          <MCPArguments draft={args} onChange={setArgs} disabled={busy} />
          <TextInput
            label="ENV"
            value={form.env ?? ''}
            onChange={(env) => patch({ env })}
            isDisabled={busy}
          />
        </>
      )}
      <TextInput
        type="password"
        autoComplete="new-password"
        label={t('mcpSecret')}
        description={form.transport === 'http' ? 'Bearer / OAuth JSON' : undefined}
        value={secret}
        onChange={setSecret}
        isDisabled={busy || clear}
      />
      {form.hasSecret && (
        <Switch label={t('mcpClear')} value={clear} onChange={setClear} isDisabled={busy} />
      )}
      <PanelHeading title={t('mcpConfig')} />
      <Grid columns={{ minWidth: 176, max: 3 }} gap={4}>
        <Switch
          label={t('mcpEnable')}
          value={!form.disabled}
          isDisabled={busy}
          onChange={(v) => patch({ disabled: !v })}
        />
        <Switch
          label="Sampling"
          value={!!form.sampling}
          isDisabled={busy}
          onChange={(sampling) => patch({ sampling })}
        />
        <Switch
          label="Roots"
          value={!!form.roots}
          isDisabled={busy}
          onChange={(roots) => patch({ roots })}
        />
      </Grid>
    </VStack>
  );
}
