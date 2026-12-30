// Purpose: Manage workspace MCP connections and inspect server capabilities.
// Pattern: Scoped settings panel with lazy server queries and cancellable operations.
// Usage: Settings mounts the panel for the active workspace.
// Related: webui/src/pages/workspace/ui/settings/settings.tsx, api/meca/v1/control.proto.

import { AlertDialog } from '@astryxdesign/core/AlertDialog';
import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { List, ListItem } from '@astryxdesign/core/List';
import { Selector } from '@astryxdesign/core/Selector';
import { Text } from '@astryxdesign/core/Text';
import { TextArea } from '@astryxdesign/core/TextArea';
import { TextInput } from '@astryxdesign/core/TextInput';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { lazy, Suspense, useEffect, useMemo, useRef, useState } from 'react';
import {
  argumentDraft,
  argumentValues,
  blank,
  inspector,
  type Server,
  serverList,
} from '@/pages/workspace/model/settings/mcp';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { MCPAdd } from '@/pages/workspace/ui/settings/mcp-add';
import { MCPFields } from '@/pages/workspace/ui/settings/mcp-fields';
import { MCPInput } from '@/pages/workspace/ui/settings/mcp-input';
import { MCPOutput } from '@/pages/workspace/ui/settings/mcp-output';
import { SettingsActions } from '@/pages/workspace/ui/settings/settings-actions';
import { call } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

const MCPApp = lazy(() => import('@/pages/workspace/ui/settings/mcp-app'));
export default function MCPSettings({
  workspace,
  active,
  onDirty,
}: {
  workspace: string;
  active: boolean;
  onDirty: (value: boolean) => void;
}) {
  const t = useLocale();
  const cache = useQueryClient();
  const servers = useQuery({
    queryKey: ['mcp', workspace],
    enabled: active,
    gcTime: 0,
    retry: false,
    queryFn: async ({ signal }) =>
      inspector(
        (await call(workspace, { mcp: { action: 'catalog' } }, signal)).mcp.resultJson ?? '{}'
      ),
  });
  const methods = servers.data?.methods;
  const methodOptions = useMemo(
    () => methods?.map((value) => ({ value, label: value })) ?? [],
    [methods]
  );
  const [page, setPage] = useState<'home' | 'add' | 'servers' | 'detail' | 'form' | 'remove'>(
    'home'
  );
  const [form, setForm] = useState(blank),
    [args, setArgs] = useState(() => argumentDraft()),
    [secret, setSecret] = useState(''),
    [clear, setClear] = useState(false);
  const [search, setSearch] = useState(''),
    [query, setQuery] = useState(''),
    [matches, setMatches] = useState<Server[]>([]);
  const [output, setOutput] = useState(''),
    [error, setError] = useState(''),
    [params, setParams] = useState('{}');
  const [method, setMethod] = useState('tools/list'),
    [busy, setBusy] = useState(false);
  const pending = useRef<AbortController | null>(null);
  useEffect(
    () => () => {
      pending.current?.abort();
    },
    []
  );
  function select(s: Server, edit: boolean) {
    setForm(s);
    setSecret('');
    setClear(false);
    setArgs(argumentDraft(s.args));
    setParams('{}');
    setOutput('');
    setHTML('');
    setError('');
    setPage(edit ? 'form' : 'detail');
  }
  const [html, setHTML] = useState('');
  function back() {
    onDirty(false);
    pending.current?.abort();
    pending.current = null;
    setBusy(false);
    setError('');
    setOutput('');
    setHTML('');
    setSecret('');
    if (page === 'remove') setPage('detail');
    else if (page === 'form' && form.revision) {
      const original = rows.find((s) => s.revision === form.revision);
      if (original) select(original, false);
      else setPage('servers');
    } else if (page === 'form') setPage('add');
    else if (page === 'detail') {
      setPage('servers');
      void servers.refetch();
    } else setPage('home');
  }
  async function run(action: string) {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setError('');
    setOutput('');
    setHTML('');
    try {
      const saving = action === 'save';
      const { name, scope, transport, target, env, revision, disabled } = form;
      const values = transport === 'stdio' && saving ? argumentValues(args) : [];
      if (!values) throw new Error(t('invalidArgs'));
      const payload =
        action === 'registry'
          ? { action, paramsJson: JSON.stringify({ search: query }) }
          : {
              action,
              name,
              scope,
              revision,
              transport,
              target,
              env,
              disabled,
              sampling: form.sampling,
              roots: form.roots,
              args: values,
              secret: saving ? secret : undefined,
              clearSecret: saving && clear,
              paramsJson: methods?.includes(action) ? params : undefined,
            };
      const result =
        (await call(workspace, { mcp: payload }, controller.signal)).mcp.resultJson ?? '{}';
      controller.signal.throwIfAborted();
      if (action === 'registry') setMatches(serverList(result));
      else if (saving || action === 'remove' || action === 'disconnect') {
        const updated = serverList(result);
        await cache.cancelQueries({ queryKey: ['mcp', workspace], exact: true });
        controller.signal.throwIfAborted();
        cache.setQueryData<ReturnType<typeof inspector>>(['mcp', workspace], (prev) =>
          prev ? { ...prev, servers: updated } : undefined
        );
        if (!servers.data) void servers.refetch();
        setSecret('');
        setForm(blank);
        onDirty(false);
        setArgs([]);
        setPage('servers');
      } else {
        if (action === 'resources/read') {
          const content = JSON.parse(result)?.contents?.[0];
          if (content?.mimeType === 'text/html;profile=mcp-app' && typeof content.text === 'string')
            setHTML(content.text);
        }
        setOutput(result);
      }
    } catch (e) {
      if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'MCP');
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        setBusy(false);
      }
    }
  }
  const button = (label: string, action: string) => (
    <Button label={label} isDisabled={busy} onClick={() => void run(action)} />
  );
  const edit =
    <T,>(update: (value: T) => void) =>
    (value: T) => {
      onDirty(true);
      update(value);
    };
  const rows = servers.data?.servers ?? [];
  const filtered = useMemo(() => {
    const needle = search.toLowerCase();
    return needle ? rows.filter((row) => row.name.toLowerCase().includes(needle)) : rows;
  }, [rows, search]);
  return (
    <VStack hidden={!active} data-slot="settings-page" gap={4}>
      <PanelHeading
        title={
          page === 'form' ? (form.transport === 'stdio' ? 'STDIO' : 'Streamable HTTP') : t('mcp')
        }
      />
      {page !== 'home' && (
        <HStack>
          <Button variant="ghost" label={t('back')} onClick={back} />
        </HStack>
      )}
      {(error || servers.error) && (
        <Banner status="error" title={error || servers.error?.message || 'MCP'} />
      )}
      {active && (busy || rows.length > 0) && <MCPInput workspace={workspace} busy={busy} />}
      {busy && <Text>{t('loading')}</Text>}
      {page === 'home' && (
        <List>
          <ListItem label={t('mcpAdd')} onClick={() => setPage('add')} />
          <ListItem label={`${t('mcp')} (${rows.length})`} onClick={() => setPage('servers')} />
        </List>
      )}
      {page === 'servers' && (
        <>
          <TextInput label={t('search')} value={search} onChange={setSearch} />
          <List>
            {filtered.map((s) => (
              <ListItem
                key={s.revision}
                label={s.name}
                description={[s.scope, s.transport, s.status].join(' · ')}
                onClick={() => select(s, false)}
              />
            ))}
          </List>
        </>
      )}
      {page === 'add' && (
        <MCPAdd
          busy={busy}
          matches={matches}
          query={query}
          setQuery={setQuery}
          search={() => void run('registry')}
          select={(server) => select(server, true)}
        />
      )}
      {page === 'form' && (
        <>
          <MCPFields
            form={form}
            args={args}
            secret={secret}
            clear={clear}
            busy={busy}
            patch={edit((value: Partial<Server>) => setForm({ ...form, ...value }))}
            setArgs={edit(setArgs)}
            setSecret={edit(setSecret)}
            setClear={edit(setClear)}
          />
          {active && <SettingsActions busy={busy} onSave={() => void run('save')} />}
        </>
      )}
      {page === 'detail' && (
        <>
          <PanelHeading title={form.name} />
          <Text>{form.target}</Text>
          <HStack gap={2} wrap="wrap">
            <Button label={t('mcpConfig')} onClick={() => select(form, true)} />
            <Button variant="destructive" label={t('remove')} onClick={() => setPage('remove')} />
          </HStack>
          {!form.disabled && (
            <>
              <HStack gap={2} wrap="wrap">
                {button(t('mcpTest'), 'connect')}
                {button(t('mcpReconnect'), 'reconnect')}
                {button(t('mcpDisconnect'), 'disconnect')}
              </HStack>
              <Selector label="MCP" value={method} onChange={setMethod} options={methodOptions} />
              <TextArea label={`${t('mcpParams')} (JSON)`} value={params} onChange={setParams} />
              {button(method, method)}
              {active && html && (
                <Suspense fallback={null}>
                  <MCPApp workspace={workspace} server={form} html={html} />
                </Suspense>
              )}
              {output && <MCPOutput raw={output} />}
            </>
          )}
        </>
      )}
      {active && page === 'remove' && (
        <AlertDialog
          isOpen
          title={t('remove')}
          description={form.name}
          cancelLabel={t('back')}
          actionLabel={t('remove')}
          isActionLoading={busy}
          onOpenChange={(open) => {
            if (!open && !busy) setPage('detail');
          }}
          onAction={() => run('remove')}
        />
      )}
    </VStack>
  );
}
