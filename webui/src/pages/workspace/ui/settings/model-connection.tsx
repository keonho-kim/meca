// Purpose: Show all providers at once and expose only fields required by the connection.
// Pattern: Controlled form section sharing the model draft and provider catalog.
// Usage: ModelFields keeps connection edits separate from generation controls.
// Related: webui/src/pages/workspace/ui/settings/model-form.tsx, webui/src/app/styles/settings-theme.ts.

import { Grid } from '@astryxdesign/core/Grid';
import { VStack } from '@astryxdesign/core/Layout';
import { RadioList, RadioListItem } from '@astryxdesign/core/RadioList';
import { Text } from '@astryxdesign/core/Text';
import { TextInput } from '@astryxdesign/core/TextInput';
import { Controller, type UseFormReturn } from 'react-hook-form';
import type { ModelValues } from '@/pages/workspace/model/model-values';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { ExternalModelFields } from '@/pages/workspace/ui/settings/external-model-fields';
import type { ProviderJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
import { describeValidation } from '@/shared/lib/errors';

export function ModelConnection({
  form,
  providers,
  busy,
  onProvider,
  external,
  credentialSaved,
  environmentKey,
}: {
  form: UseFormReturn<ModelValues>;
  providers: ProviderJson[];
  busy: boolean;
  onProvider: (id: string) => void;
  external: boolean;
  credentialSaved?: boolean;
  environmentKey?: string;
}) {
  const t = useLocale();
  const error = (key: keyof ModelValues) =>
    form.formState.errors[key]?.message
      ? { type: 'error' as const, message: describeValidation(key, t) }
      : undefined;
  return (
    <VStack gap={4}>
      <PanelHeading title={t('modelConnection')} />
      <Controller
        control={form.control}
        name="provider"
        render={({ field }) => (
          <RadioList
            size="sm"
            label={t('provider')}
            value={field.value}
            htmlName={field.name}
            isDisabled={busy}
            onChange={onProvider}
            status={error('provider')}
            controlClassName="meca-provider-grid"
          >
            {providers.map(({ id, name }) => (
              <RadioListItem
                key={id}
                value={id ?? ''}
                label={
                  <Text
                    weight={field.value === id ? 'semibold' : 'normal'}
                    color={field.value === id ? 'accent' : 'primary'}
                  >
                    {name ?? id}
                  </Text>
                }
              />
            ))}
          </RadioList>
        )}
      />
      {external ? (
        <Grid columns={{ minWidth: 185, max: 3 }} gap={3}>
          <ExternalModelFields form={form} busy={busy} />
        </Grid>
      ) : (
        <Grid columns={{ minWidth: 258, max: 2 }} gap={4} align="end">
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
                  credentialSaved
                    ? t('keySaved')
                    : !field.value && environmentKey
                      ? `${t('keyEnvironment')} · ${environmentKey}`
                      : t('keyEmpty')
                }
              />
            )}
          />
        </Grid>
      )}
    </VStack>
  );
}
