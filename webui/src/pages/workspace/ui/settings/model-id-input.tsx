// Purpose: Keep editable model identifiers distinct from committed Typeahead selections.
// Pattern: Controlled form adapter over a public Astryx input.
// Usage: ModelFields keys this adapter by connection and restored default to reset its query lifetime.
// Related: webui/src/pages/workspace/ui/settings/model-fields.tsx, webui/e2e/settings/model-selection.cross.spec.ts.
import { HStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { Typeahead, type TypeaheadProps } from '@astryxdesign/core/Typeahead';
import { useMemo, useRef, useState } from 'react';

import type { ModelCandidateJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

type ModelItem = { id: string; label: string; search: string; model?: ModelCandidateJson };
function usd(rate?: string) {
  return rate ? `$${rate}` : '—';
}

type Props = Pick<
  TypeaheadProps<ModelItem>,
  'ref' | 'label' | 'onBlur' | 'isDisabled' | 'status' | 'description'
> & {
  value: string;
  loadModels: () => Promise<ModelCandidateJson[]>;
  openRouter: boolean;
  candidate?: ModelCandidateJson;

  onChange: (value: string) => void;
  onSelect: (id: string) => Promise<void>;
};

export function ModelIdInput({
  value,
  onChange,
  onSelect,
  openRouter,
  candidate,
  loadModels,
  description,
  ...field
}: Props) {
  const t = useLocale();
  const source = useMemo(() => {
    let catalog: ModelCandidateJson[] | undefined;
    let entries: ModelItem[] = [];
    let recommended: ModelItem[] = [];
    // Discover once on focus. Filter locally so an old result cannot stay
    // visible but unselectable during the remote-source debounce interval.
    const items = async (query: string) => {
      const models = query && catalog ? catalog : await loadModels();
      if (catalog !== models) {
        catalog = models;
        entries = [];
        recommended = [];
        for (const model of models) {
          const id = model.id;
          if (!id) continue;
          const search = (model.catalogName ? `${id} ${model.catalogName}` : id).toLowerCase();
          const item = { id, label: id, search, model };
          entries.push(item);
          if (model.recommended) recommended.push(item);
        }
      }
      const text = query.trim().toLowerCase();
      if (!text) return openRouter ? recommended : entries;
      const words = text.split(/\s+/);
      return entries.filter((item) => words.every((word) => item.search.includes(word)));
    };
    return { bootstrap: () => items(''), search: items };
  }, [loadModels, openRouter]);
  const hint = openRouter ? t('modelRates') : undefined;

  const [editing, setEditing] = useState(false);
  const selectionClearsQuery = useRef(false);
  return (
    <Typeahead
      {...field}
      isRequired
      hasEntriesOnFocus
      debounceMs={0}
      maxMenuItems={openRouter ? 30 : undefined}
      searchSource={source}
      description={
        description ??
        (hint && candidate
          ? `${hint} · ${usd(candidate.inputUsdPerMillion)} / ${usd(candidate.outputUsdPerMillion)}`
          : hint)
      }
      renderItem={(item) =>
        openRouter && item.model ? (
          <HStack width="100%" justify="between" align="center" wrap="wrap" gap={1}>
            <Text>{item.label}</Text>
            <Text type="supporting" color="secondary">
              {t('inputTokens')} {usd(item.model.inputUsdPerMillion)} · {t('outputTokens')}{' '}
              {usd(item.model.outputUsdPerMillion)} / 1M
            </Text>
          </HStack>
        ) : (
          item.label
        )
      }
      value={!editing && value ? { id: value, label: value, search: value.toLowerCase() } : null}
      onChange={async (item) => {
        selectionClearsQuery.current = item !== null;
        setEditing(false);
        onChange(item?.id ?? '');
        if (item) await onSelect(item.id);
      }}
      onChangeQuery={(query) => {
        // A committed choice clears the widget's query, not the form value.
        const reset = selectionClearsQuery.current && query === '';
        selectionClearsQuery.current = false;
        if (!reset) {
          setEditing(true);
          onChange(query);
        }
      }}
    />
  );
}
