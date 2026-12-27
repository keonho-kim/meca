// Purpose: Summarize a model's reported capabilities without triggering additional requests.
// Pattern: Responsive read-only projection over a matched model record.
// Usage: ModelFields supplies the current catalog entry or exact saved profile.
// Related: webui/src/pages/workspace/ui/settings/model-fields.tsx.
import { Grid } from '@astryxdesign/core/Grid';
import { useMediaQuery } from '@astryxdesign/core/hooks';
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import type { ModelCandidateJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

export function ModelSummary({ name, model }: { name: string; model?: ModelCandidateJson }) {
  const t = useLocale();
  const locale = useAstryxLocale();
  const compact = useMediaQuery('(max-width: 640px), (max-height: 540px)');
  if (!name || !model) return null;
  const image = model.imageInputState;
  const cards = [
    [t('modelId'), name],
    [t('modelContext'), model.contextWindow ? model.contextWindow.toLocaleString(locale) : '—'],
    [
      t('modelVision'),
      image === 'supported' || model.imageInputSupported
        ? t('on')
        : image === 'unsupported'
          ? t('off')
          : '—',
    ],
  ] as const;
  if (compact) {
    // The editable model ID remains in the form. Avoid filling a small screen
    // with missing values before the first actionable control.
    const facts = cards.slice(1).filter(([, value]) => value !== '—');
    if (facts.length === 0) return null;
    return (
      <Text type="supporting" hasTabularNumbers>
        {facts.map(([key, value]) => `${key} ${value}`).join(' · ')}
      </Text>
    );
  }
  return (
    <Grid columns={{ minWidth: 180, max: 3 }} gap={3}>
      {cards.map(([title, value]) => (
        <VStack key={title} gap={1}>
          <Text type="supporting" color="secondary">
            {title}
          </Text>
          <Text
            color={value === '—' ? 'secondary' : 'primary'}
            weight="semibold"
            hasTabularNumbers
            maxLines={1}
          >
            {value}
          </Text>
        </VStack>
      ))}
    </Grid>
  );
}
