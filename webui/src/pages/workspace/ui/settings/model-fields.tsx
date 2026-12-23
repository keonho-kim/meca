// Purpose: Bind validated model values to official Astryx form fields and autocomplete.
// Pattern: Controlled React Hook Form field composition.
// Usage: ModelForm supplies provider metadata, current capabilities and native mutation state.
// Related: webui/src/pages/workspace/ui/settings/model-form.tsx, webui/src/pages/workspace/ui/settings/model-id-input.tsx.

import { FormLayout } from '@astryxdesign/core/FormLayout';
import { RadioList, RadioListItem } from '@astryxdesign/core/RadioList';
import { Selector } from '@astryxdesign/core/Selector';
import { TextInput } from '@astryxdesign/core/TextInput';
import { Controller, type UseFormReturn, useWatch } from 'react-hook-form';
import { type ModelValues, splitRouting } from '@/pages/workspace/model/model-values';
import { ExternalModelFields } from '@/pages/workspace/ui/settings/external-model-fields';
import { ModelIdInput } from '@/pages/workspace/ui/settings/model-id-input';
import type { ModelCandidateJson, ProviderJson, SnapshotJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
import { describeValidation } from '@/shared/lib/errors';
export function ModelFields({
  form,
  providers,
  profile,
  candidate,
  busy,
  onProvider,
  discovering,
  loadModels,
}: {
  form: UseFormReturn<ModelValues>;
  providers: ProviderJson[];
  profile: SnapshotJson['model'];
  candidate: ModelCandidateJson | undefined;
  busy: boolean;
  onProvider: (id: string) => void;
  discovering: boolean;
  loadModels: () => Promise<ModelCandidateJson[]>;
}) {
  const t = useLocale();
  const [provider, endpoint, externalApp, externalRef, externalVersion] = useWatch({
    control: form.control,
    name: ['provider', 'endpoint', 'externalApp', 'externalRef', 'externalVersion'],
  });
  const external = provider === 'external';
  const environmentKey = providers.find(
    (p) => p.id === provider && p.endpoint === endpoint.trim().replace(/\/+$/, '')
  )?.environmentKey;
  const openRouter = provider === 'openrouter';
  const modelInputKey = JSON.stringify([
    provider,
    endpoint,
    externalApp,
    externalRef,
    externalVersion,
    form.formState.defaultValues?.model,
  ]);
  const linkedEffort = provider === 'openai' || provider === 'gemini' || provider === 'claude';
  const capabilities =
    candidate ??
    (!linkedEffort || profile?.model === form.getValues('model') ? profile : undefined);
  const effortLevels = capabilities?.reasoningLevels ?? [];
  const hasEffort = effortLevels.length > 0;
  const canThink = hasEffort || (candidate?.reasoningOn ?? profile?.thinkingSupported);
  const error = (key: keyof ModelValues) => {
    const message = form.formState.errors[key]?.message;
    return message ? { type: 'error' as const, message: describeValidation(key, t) } : undefined;
  };
  return (
    <FormLayout direction="vertical">
      <Controller
        control={form.control}
        name="provider"
        render={({ field }) => (
          <Selector
            label={t('provider')}
            value={field.value}
            isDisabled={busy}
            options={providers.map((v) => ({ value: v.id ?? '', label: v.name ?? v.id ?? '' }))}
            onChange={onProvider}
            status={error('provider')}
          />
        )}
      />
      {external ? (
        <ExternalModelFields form={form} busy={busy} />
      ) : (
        <>
          {' '}
          <Controller
            control={form.control}
            name="endpoint"
            render={({ field }) => (
              <TextInput
                ref={field.ref}
                htmlName={field.name}
                type="url"
                inputMode="url"
                isRequired
                hasAutoCorrect={false}
                hasSpellCheck={false}
                autoCapitalize="none"
                label={t('endpoint')}
                value={field.value}
                isDisabled={busy}
                autoComplete="off"
                onChange={(value) => {
                  if (value !== field.value) {
                    form.setValue('credential', '', { shouldDirty: true });
                    form.setValue('model', '', { shouldDirty: true });
                  }
                  field.onChange(value);
                }}
                onBlur={field.onBlur}
                status={error('endpoint')}
              />
            )}
          />
          <Controller
            control={form.control}
            name="credential"
            render={({ field }) => (
              <TextInput
                ref={field.ref}
                htmlName={field.name}
                label={t('apiKey')}
                value={field.value}
                type="password"
                isDisabled={busy}
                autoComplete="new-password"
                onChange={field.onChange}
                onBlur={field.onBlur}
                status={error('credential')}
                description={
                  profile?.credentialSaved
                    ? t('keySaved')
                    : !field.value && environmentKey
                      ? `${t('keyEnvironment')} · ${environmentKey}`
                      : t('keyEmpty')
                }
              />
            )}
          />
        </>
      )}
      {openRouter && (
        <Controller
          control={form.control}
          name="routing"
          render={({ field }) => (
            <RadioList
              size="sm"
              label={t('executionMode')}
              htmlName="routing"
              value={field.value}
              onChange={field.onChange}
              isDisabled={busy}
            >
              <RadioListItem value="standard" label={t('routingStandard')} />
              <RadioListItem value="nitro" label={t('routingNitro')} />
              <RadioListItem value="floor" label={t('routingFloor')} />
            </RadioList>
          )}
        />
      )}
      <Controller
        control={form.control}
        name="model"
        render={({ field }) => (
          <ModelIdInput
            key={modelInputKey}
            ref={field.ref}
            onBlur={field.onBlur}
            label={t('modelId')}
            value={field.value}
            loadModels={loadModels}
            openRouter={openRouter}
            candidate={candidate}
            onChange={(value) => {
              if (linkedEffort && value !== field.value) {
                form.setValue('thinking', 'default', { shouldDirty: true });
                form.setValue('effort', '', { shouldDirty: true });
              }
              if (openRouter) {
                const parsed = splitRouting(value.trim());
                if (parsed.routing !== 'standard') {
                  form.setValue('routing', parsed.routing, { shouldDirty: true });
                  field.onChange(parsed.model);
                  return;
                }
              }
              field.onChange(value);
            }}
            onSelect={async (id) => {
              if (external) {
                const models = await loadModels();
                const candidate = models.find((model) => model.id === id);
                if (candidate?.external?.ref)
                  form.setValue('externalRef', candidate.external.ref, { shouldDirty: true });
              }
            }}
            isDisabled={busy}
            status={error('model')}
            description={discovering ? t('loading') : undefined}
          />
        )}
      />
      <Controller
        control={form.control}
        name="thinking"
        render={({ field }) => (
          <Selector
            label={t('thinking')}
            value={field.value}
            isDisabled={busy}
            options={[
              { value: 'default', label: t('default') },
              { value: 'on', label: t('on'), disabled: linkedEffort && !canThink },
              {
                value: 'off',
                label: t('off'),
                disabled: linkedEffort
                  ? !capabilities?.reasoningOff
                  : capabilities?.reasoningOff === false,
              },
            ]}
            onChange={(value) => {
              field.onChange(value);
              if (linkedEffort && value !== 'on')
                form.setValue('effort', '', { shouldDirty: true });
            }}
          />
        )}
      />
      <Controller
        control={form.control}
        name="effort"
        render={({ field }) => (
          <Selector
            label={t('effort')}
            value={field.value}
            isDisabled={busy || (linkedEffort && !hasEffort)}
            options={[
              { value: '', label: t('default') },
              ...effortLevels.map((value) => ({ value, label: value })),
              ...(field.value && !effortLevels.includes(field.value)
                ? [{ value: field.value, label: field.value }]
                : []),
            ]}
            onChange={(value) => {
              field.onChange(value);
              if (linkedEffort && value) form.setValue('thinking', 'on', { shouldDirty: true });
            }}
          />
        )}
      />
    </FormLayout>
  );
}
