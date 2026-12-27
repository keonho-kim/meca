// Purpose: Edit and diagnose the server's global default model.
// Pattern: React Hook Form with Zod validation and native API mutations.
// Usage: Settings keeps one model draft until it is saved or discarded.
// Related: webui/src/pages/workspace/ui/settings/settings.tsx, api/meca/v1/control.proto.

import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { FieldStatus } from '@astryxdesign/core/FieldStatus';
import { VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { zodResolver } from '@hookform/resolvers/zod';
import { useQuery } from '@tanstack/react-query';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { reportError } from '@/entities/server-session';
import { invalidate } from '@/pages/workspace/api/cache-refresh';
import {
  capabilitiesOptions,
  defaultModelOptions,
  stateOptions,
} from '@/pages/workspace/api/queries';
import { useModelCandidates } from '@/pages/workspace/model/model-candidates';
import {
  type ModelValues,
  modelConnection,
  modelSchema,
  requestModel,
  restoredModel,
} from '@/pages/workspace/model/model-values';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { ModelFields } from '@/pages/workspace/ui/settings/model-fields';
import { SettingsActions } from '@/pages/workspace/ui/settings/settings-actions';
import { call, queries } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
import { captureError, describeError } from '@/shared/lib/errors';
import { SaveConfirmation } from '@/shared/ui/save-confirmation';

export function ModelForm({
  active,
  onDirty,
  onBusy,
  onSaved,
}: {
  active: boolean;
  onDirty: (dirty: boolean) => void;
  onBusy: (busy: boolean) => void;
  onSaved: () => void;
}) {
  const t = useLocale(),
    state = useQuery({ ...defaultModelOptions, enabled: active });
  const capabilities = useQuery({ ...capabilitiesOptions, enabled: active });
  const providers = useQuery({
    queryKey: ['providers'],
    enabled: active,
    queryFn: async ({ signal }) =>
      (await call('', { providers: {} }, signal)).providers.items ?? [],
  });
  const candidates = useModelCandidates();
  const [busy, setBusy] = useState(false);
  const [proposed, setProposed] = useState<ModelValues | null>(null);
  const [status, setStatus] = useState<'' | 'diagnosed' | 'saved'>(''),
    [error, setError] = useState<Error | string>('');
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    onBusy(busy);
    return () => onBusy(false);
  }, [busy, onBusy]);
  const request = () => {
    controller.current?.abort();
    controller.current = new AbortController();
    return controller.current.signal;
  };
  const form = useForm<ModelValues>({
    resolver: zodResolver(modelSchema),
    defaultValues: {
      provider: 'ollama',
      endpoint: 'http://127.0.0.1:11434',
      model: '',
      routing: 'standard',
      credential: '',
      thinking: 'default',
      effort: '',
    },
  });
  const { isDirty } = form.formState;
  useEffect(() => {
    onDirty(isDirty);
  }, [isDirty, onDirty]);
  useEffect(() => {
    if (!state.data || isDirty) return;
    const model = state.data.model;
    if (model) form.reset(restoredModel(model));
  }, [state.data, isDirty, form.reset]);

  const [provider, endpoint, credential, model, externalApp, externalRef, externalVersion] =
    useWatch({
      control: form.control,
      name: [
        'provider',
        'endpoint',
        'credential',
        'model',
        'externalApp',
        'externalRef',
        'externalVersion',
      ],
    });
  useEffect(candidates.reset, [
    provider,
    endpoint,
    credential,
    externalApp,
    externalRef,
    externalVersion,
    candidates.reset,
  ]);
  const loadModels = useCallback(
    () =>
      candidates.load({
        provider,
        endpoint,
        credential,
        externalApp,
        externalRef,
        externalVersion,
      }),
    [candidates.load, provider, endpoint, credential, externalApp, externalRef, externalVersion]
  );
  const saved = state.data?.model;
  const profile = (
    provider === 'external'
      ? saved?.external?.app === externalApp &&
        saved?.external?.ref === externalRef &&
        saved?.external?.version === externalVersion
      : saved?.provider === provider && saved.endpoint === endpoint
  )
    ? saved
    : undefined;
  const candidate = candidates.models.find((item) => item.id === model);
  const ready = state.isSuccess && providers.isSuccess;
  const diagnose = form.handleSubmit(async (value) => {
    setBusy(true);
    setStatus('');
    setError('');
    try {
      await call(
        '',
        {
          diagnoseModel: {
            ...modelConnection(value),
            model: requestModel(value),
          },
        },
        request()
      );
      setStatus('diagnosed');
    } catch (error) {
      if (!controller.current?.signal.aborted) {
        setError(captureError(error));
        reportError(error);
      }
    } finally {
      setBusy(false);
    }
  });
  const save = async (value: ModelValues) => {
    if (busy || !isDirty) return;
    setBusy(true);
    setStatus('');
    setError('');
    try {
      const reply = await call(
        '',
        {
          setModel: {
            defaultModel: true,
            ...modelConnection(value),
            model: requestModel(value),
            ...(value.thinking === 'default' ? {} : { thinking: value.thinking === 'on' }),
            ...(value.effort ? { reasoningEffort: value.effort } : {}),
          },
        },
        request()
      );
      queries.setQueryData(defaultModelOptions.queryKey, reply.state);
      form.reset({ ...value, credential: '' });
      const selected = useWorkspaceStore.getState().selection;
      if (selected.session) invalidate(stateOptions(selected).queryKey);
      setStatus('saved');
      setProposed(null);
      onSaved();
    } catch (error) {
      if (!controller.current?.signal.aborted) {
        setError(captureError(error));
        reportError(error);
      }
    } finally {
      setBusy(false);
    }
  };
  const submit = form.handleSubmit((value) => {
    setError('');
    setProposed(value);
  });
  return (
    <VStack
      as="form"
      hidden={!active}
      gap={4}
      data-slot="settings-page"
      aria-label={t('model')}
      onSubmit={submit}
    >
      <SaveConfirmation
        open={!!proposed}
        busy={busy}
        error={describeError(error, t)}
        close={() => setProposed(null)}
        save={() => {
          if (proposed) void save(proposed);
        }}
      />
      {(state.error || providers.error) && (
        <>
          <Banner status="error" title={describeError(state.error ?? providers.error, t)} />
          <Button
            label={t('retry')}
            size="sm"
            onClick={() => {
              if (state.error) void state.refetch();
              if (providers.error) void providers.refetch();
            }}
          />
        </>
      )}
      {(error || candidates.error) && (
        <Banner status="error" title={describeError(error || candidates.error, t)} />
      )}
      {saved?.external && saved.externalStatus !== 'connected' && (
        <Banner status="warning" title={t('externalUnavailable')} />
      )}
      <Text type="supporting" color="secondary">
        {t('defaultModelHelp')}
      </Text>
      <ModelFields
        form={form}
        providers={[
          ...(providers.data ?? []),
          ...(capabilities.data?.host?.enabled || saved?.external
            ? [{ id: 'external', name: t('externalConnection') }]
            : []),
        ]}
        profile={profile}
        candidate={candidate}
        discovering={candidates.pending}
        loadModels={loadModels}
        busy={busy || !ready}
        onProvider={(id) => {
          if (id === provider) return;
          form.setValue('provider', id, { shouldDirty: true });
          form.setValue('credential', '', { shouldDirty: true });
          form.setValue('model', '', { shouldDirty: true });
          form.setValue('routing', 'standard', { shouldDirty: true });
          form.setValue('thinking', 'default', { shouldDirty: true });
          form.setValue('effort', '', { shouldDirty: true });
          const next = providers.data?.find((v) => v.id === id);
          if (id === 'external') form.setValue('endpoint', '', { shouldDirty: true });
          if (next?.endpoint) form.setValue('endpoint', next.endpoint, { shouldDirty: true });
        }}
      />
      {status && <FieldStatus type="success" message={t(status)} />}
      {active && (
        <SettingsActions busy={busy} disabled={!ready || !isDirty} onSave={() => void submit()}>
          <Button label={t('diagnose')} onClick={() => diagnose()} isDisabled={busy || !ready} />
        </SettingsActions>
      )}
    </VStack>
  );
}
