// Purpose: Define the validated model form values used by the controller and Astryx fields.
// Pattern: Zod boundary schema.
// Usage: ModelForm validates saves; ModelFields binds the same typed fields.
// Related: webui/src/pages/workspace/ui/settings/model-form.tsx, webui/src/pages/workspace/ui/settings/model-fields.tsx.
import * as z from 'zod/mini';
import type { SnapshotJson } from '@/shared/api';
export const modelSchema = z
  .object({
    provider: z.string().check(z.minLength(1)),
    endpoint: z.string(),
    externalApp: z.optional(z.string()),
    externalRef: z.optional(z.string()),
    externalVersion: z.optional(z.string()),
    routing: z.enum(['standard', 'nitro', 'floor']),
    model: z.string().check(z.trim(), z.minLength(1)),
    credential: z.string().check(
      z.maxLength(2048),
      z.refine((v) => !/[\r\n\0]/.test(v))
    ),
    thinking: z.enum(['default', 'on', 'off']),
    effort: z.string(),
  })
  .check(
    z.refine(
      (v) =>
        v.provider === 'external' || (/^https?:\/\//i.test(v.endpoint) && URL.canParse(v.endpoint)),
      { path: ['endpoint'] }
    ),
    z.refine((v) => v.provider !== 'external' || !!v.externalApp?.trim(), {
      path: ['externalApp'],
    }),
    z.refine((v) => v.provider !== 'external' || !!v.externalRef?.trim(), {
      path: ['externalRef'],
    }),
    z.refine((v) => v.provider !== 'external' || !!v.externalVersion?.trim(), {
      path: ['externalVersion'],
    }),
    z.refine((v) => v.provider !== 'external' || !v.credential, { path: ['credential'] })
  );
export function modelConnection(
  v: Pick<
    ModelValues,
    'provider' | 'endpoint' | 'credential' | 'externalApp' | 'externalRef' | 'externalVersion'
  >
) {
  return v.provider === 'external'
    ? {
        external: {
          app: v.externalApp ?? '',
          ref: v.externalRef ?? '',
          version: v.externalVersion ?? '',
        },
      }
    : { provider: v.provider, endpoint: v.endpoint, credential: v.credential };
}
export type ModelValues = z.infer<typeof modelSchema>;

export function splitRouting(id: string) {
  if (id.endsWith(':nitro')) return { model: id.slice(0, -6), routing: 'nitro' as const };
  if (id.endsWith(':floor')) return { model: id.slice(0, -6), routing: 'floor' as const };
  return { model: id, routing: 'standard' as const };
}

export function requestModel({ provider, model, routing }: ModelValues) {
  if (provider !== 'openrouter') return model;
  const base = splitRouting(model).model;
  return routing === 'standard' ? base : `${base}:${routing}`;
}

export function restoredModel(model: NonNullable<SnapshotJson['model']>): ModelValues {
  return {
    provider: model.external ? 'external' : (model.provider ?? 'ollama'),
    endpoint: model.endpoint ?? '',
    ...(model.provider === 'openrouter' && !model.external
      ? splitRouting(model.model ?? '')
      : { model: model.model ?? '', routing: 'standard' as const }),
    credential: '',
    thinking: model.thinking === undefined ? 'default' : model.thinking ? 'on' : 'off',
    effort: model.reasoningEffort ?? '',
    externalApp: model.external?.app ?? '',
    externalRef: model.external?.ref ?? '',
    externalVersion: model.external?.version ?? '',
  };
}
