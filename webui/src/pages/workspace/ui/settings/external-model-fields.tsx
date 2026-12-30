// Purpose: Collect stable app-owned model references without endpoint or credential fields.
// Pattern: Typed Astryx form fields.
// Usage: ModelFields selects these controls for an external connection draft.
// Related: webui/src/pages/workspace/model/settings/model-values.ts, api/meca/v1/host.proto.
import { TextInput } from '@astryxdesign/core/TextInput';
import { Controller, type UseFormReturn } from 'react-hook-form';
import type { ModelValues } from '@/pages/workspace/model/settings/model-values';
import { useLocale } from '@/shared/i18n';
import { validationStatus } from '@/shared/lib/errors';

export function ExternalModelFields({
  form,
  busy,
}: {
  form: UseFormReturn<ModelValues>;
  busy: boolean;
}) {
  const t = useLocale();
  return (
    <>
      {(['externalApp', 'externalRef', 'externalVersion'] as const).map((name) => (
        <Controller
          key={name}
          control={form.control}
          name={name}
          render={({ field, fieldState }) => (
            <TextInput
              ref={field.ref}
              htmlName={field.name}
              label={t(name)}
              value={field.value ?? ''}
              onChange={field.onChange}
              onBlur={field.onBlur}
              isRequired
              isDisabled={busy}
              hasAutoCorrect={false}
              hasSpellCheck={false}
              autoCapitalize="none"
              status={validationStatus(fieldState.invalid, t('invalidModel'))}
            />
          )}
        />
      ))}
    </>
  );
}
