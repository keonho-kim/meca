// Purpose: Bind validated model values to official Astryx form fields and autocomplete.
// Pattern: Controlled React Hook Form field composition.
// Usage: ModelForm supplies provider metadata, current capabilities and native mutation state.
// Related: webui/src/pages/workspace/ui/settings/model-form.tsx, webui/src/pages/workspace/ui/settings/model-id-input.tsx.

import { Grid } from '@astryxdesign/core/Grid';
import { VStack } from '@astryxdesign/core/Layout';
import { RadioList, RadioListItem } from '@astryxdesign/core/RadioList';
import { Selector } from '@astryxdesign/core/Selector';
import { Controller, type UseFormReturn, useWatch } from 'react-hook-form';
import { type ModelValues, splitRouting } from '@/pages/workspace/model/model-values';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { ModelConnection } from '@/pages/workspace/ui/settings/model-connection';
import { ModelIdInput } from '@/pages/workspace/ui/settings/model-id-input';
import { ModelSummary } from '@/pages/workspace/ui/settings/model-summary';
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
  const [provider, endpoint, externalApp, externalRef, externalVersion, name] = useWatch({
    control: form.control,
    name: ['provider', 'endpoint', 'externalApp', 'externalRef', 'externalVersion', 'model'],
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
    <VStack gap={6}>
      <ModelSummary
        name={name}
        model={candidate ?? (profile?.model === name ? profile : undefined)}
      />
      <ModelConnection
        form={form}
        busy={busy}
        providers={providers}
        onProvider={onProvider}
        credentialSaved={profile?.credentialSaved}
        environmentKey={environmentKey}
        external={external}
      />
      <VStack gap={4}>
        <PanelHeading title={t('modelGeneration')} />
        {openRouter && (
          <Controller
            control={form.control}
            name="routing"
            render={({ field }) => (
              <RadioList
                size="sm"
                label={t('executionMode')}
                htmlName="routing"
                controlClassName="meca-provider-grid"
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
        <Grid columns={{ minWidth: 200, max: 2 }} gap={4}>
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
        </Grid>
      </VStack>
    </VStack>
  );
}
