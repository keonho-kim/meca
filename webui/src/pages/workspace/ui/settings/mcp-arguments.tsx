// Purpose: Edit ordered STDIO arguments without splitting shell words or dropping empty values.
// Pattern: Controlled list and bulk editor over one draft.
// Usage: MCPSettings selects the initial representation and validates before save.
// Related: webui/src/pages/workspace/model/settings/mcp.ts, webui/src/pages/workspace/ui/settings/mcp-settings.tsx.
import { createReorderable } from '@astryxdesign/core';
import { Button } from '@astryxdesign/core/Button';
import { ListInput, type ListInputColumn } from '@astryxdesign/core/ListInput';
import { TextArea } from '@astryxdesign/core/TextArea';
import { TextInput } from '@astryxdesign/core/TextInput';
import {
  type ArgumentRow,
  type ArgumentsDraft,
  argumentLimit,
  argumentRows,
  argumentValues,
  needsMultiline,
  validArgument,
} from '@/pages/workspace/model/settings/mcp';
import { useLocale } from '@/shared/i18n';

export function MCPArguments({
  draft,
  onChange,
  disabled,
}: {
  draft: ArgumentsDraft;
  onChange: (draft: ArgumentsDraft) => void;
  disabled: boolean;
}) {
  const t = useLocale();
  const label = t('mcpArgs');
  const error = { type: 'error' as const, message: t('invalidArgs') };
  if (typeof draft === 'string') {
    const values = argumentValues(draft);
    const multiline = values && needsMultiline(values);
    return (
      <>
        <TextArea
          label={`${label} (JSON)`}
          value={draft}
          onChange={onChange}
          isDisabled={disabled}
          description={multiline ? t('multilineArgs') : undefined}
          status={values ? undefined : error}
        />
        <Button
          variant="secondary"
          label={t('editRows')}
          isDisabled={disabled || !values || multiline}
          onClick={() => {
            if (values) onChange(argumentRows(values));
          }}
        />
      </>
    );
  }
  const columns: ListInputColumn<ArgumentRow>[] = [
    {
      key: 'value',
      header: label,
      renderInput: ({
        item,
        label,
        isLabelHidden,
        isDisabled,
        updateItem,
        status,
        statusVariant,
      }) => (
        <TextInput
          label={label}
          value={item.value}
          isLabelHidden={isLabelHidden}
          isDisabled={isDisabled}
          status={status}
          statusVariant={statusVariant}
          onChange={(value) => updateItem({ ...item, value })}
        />
      ),
    },
  ];
  return (
    <>
      <ListInput
        label={label}
        isLabelHidden={draft.length > 0}
        value={draft}
        columns={columns}
        getItemKey={(item) => item.id}
        isDisabled={disabled}
        maxItems={argumentLimit}
        createItem={() => ({ id: 1 + Math.max(-1, ...draft.map((row) => row.id)), value: '' })}
        onChange={onChange}
        getFieldStatus={(item) => (validArgument(item.value) ? undefined : error)}
        reorderable={createReorderable({
          onReorder: ({ key, to }) => {
            const from = draft.findIndex((row) => row.id === key);
            if (from < 0 || from === to) return;
            const next = draft.slice();
            const [item] = next.splice(from, 1);
            if (item) {
              next.splice(to, 0, item);
              onChange(next);
            }
          },
        })}
      />
      <Button
        label={`${label} (JSON)`}
        variant="secondary"
        isDisabled={disabled}
        onClick={() =>
          onChange(
            JSON.stringify(
              draft.map((item) => item.value),
              null,
              2
            )
          )
        }
      />
    </>
  );
}
