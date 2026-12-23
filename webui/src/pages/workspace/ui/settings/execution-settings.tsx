// Purpose: Edit and commit the active conversation's execution preferences.
// Pattern: Local draft reconciled with authoritative session state.
// Usage: Settings retains the draft when navigating between sections.
// Related: webui/src/pages/workspace/api/execution-state.ts, webui/src/pages/workspace/ui/settings/settings.tsx.

import { Banner } from '@astryxdesign/core/Banner';
import { VStack } from '@astryxdesign/core/Layout';
import { SegmentedControl, SegmentedControlItem } from '@astryxdesign/core/SegmentedControl';
import { Text } from '@astryxdesign/core/Text';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { reportError } from '@/entities/server-session';
import { savePreferences } from '@/pages/workspace/api/execution-state';
import { stateOptions } from '@/pages/workspace/api/queries';
import { type ExecutionMode, executionMode, modeSettings } from '@/pages/workspace/model/commands';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { activeTask } from '@/pages/workspace/model/task-state';
import type { PrepareSession } from '@/pages/workspace/model/use-composer-session';
import { ExecutionStatus } from '@/pages/workspace/ui/composer/execution-status';
import { AllUsage } from '@/pages/workspace/ui/settings/all-usage';
import { SettingsActions } from '@/pages/workspace/ui/settings/settings-actions';
import { SwarmConcurrency } from '@/pages/workspace/ui/settings/swarm-concurrency';
import { useLocale } from '@/shared/i18n';
import { captureError, describeError } from '@/shared/lib/errors';
export function ExecutionSettings({
  target,
  prepareSession,
  active,
  onDirty,
  onBusy,
}: {
  target: Target;
  prepareSession: PrepareSession;
  active: boolean;
  onDirty: (dirty: boolean) => void;
  onBusy: (busy: boolean) => void;
}) {
  const t = useLocale();
  const [draft, setDraft] = useState<{ mode?: ExecutionMode; limit?: number }>({});
  const [invalid, setInvalid] = useState(false);
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);

  const [error, setError] = useState<Error | string>('');
  const running = useWorkspaceStore((s) => !!activeTask(target, s.tasks));
  const state = useQuery({
    ...stateOptions(target),
    enabled: active && !!target.workspace,
    select: ({ model, swarm, team, swarmConcurrency }) => ({
      model,
      swarm,
      team,
      swarmConcurrency,
    }),
  });
  const current = state.data;
  const savedMode = target.session ? executionMode(current) : 'single';
  const mode = draft.mode ?? savedMode;
  const swarm = mode === 'swarm';
  const limit = draft.limit ?? current?.swarmConcurrency;
  const modeChanged = mode !== savedMode;
  const switchingSwarm = swarm !== (savedMode === 'swarm');
  const limitChanged = swarm && limit !== undefined && limit !== current?.swarmConcurrency;
  const executionDirty = modeChanged || limitChanged;

  useEffect(() => onDirty(executionDirty), [executionDirty, onDirty]);
  const saveExecution = async () => {
    if (!executionDirty || busy || !target.workspace) return;
    setBusy(true);
    onBusy(true);
    setError('');
    try {
      const destination = await prepareSession();
      await savePreferences(destination, {
        ...(modeChanged ? modeSettings(mode) : {}),
        ...(limitChanged ? { swarmConcurrency: limit } : {}),
      });
      setDraft({});
    } catch (error) {
      setError(captureError(error));
      reportError(error);
    } finally {
      setBusy(false);
      onBusy(false);
    }
  };
  return (
    <VStack hidden={!active} padding={6} gap={8}>
      {error && <Banner status="error" title={describeError(error, t)} />}
      <VStack gap={4}>
        <Text type="label" weight="semibold">
          {state.data?.model?.model && `${state.data.model.model} · `}
          {t('currentChat')}
        </Text>
        {active && <ExecutionStatus target={target} details />}
      </VStack>
      {active && <AllUsage />}
      <VStack gap={4}>
        <Text type="label" weight="semibold">
          {t('executionMode')}
        </Text>
        <ModeSelector
          mode={mode}
          active={running}
          disabled={busy || !current || !target.workspace}
          onChange={(mode) => {
            setDraft({ mode });
            setInvalid(false);
            setEditing(false);
          }}
        />
      </VStack>
      {limit !== undefined && (
        <SwarmConcurrency
          key={String(swarm)}
          value={limit}
          disabled={busy || !swarm || !target.workspace}
          onChange={(n) => setDraft((prev) => ({ ...prev, limit: n }))}
          onInvalid={setInvalid}
          onEditing={setEditing}
        />
      )}
      {active && (
        <SettingsActions
          busy={busy}
          disabled={
            !target.workspace ||
            (!executionDirty && !editing) ||
            (swarm && invalid) ||
            (switchingSwarm && running)
          }
          onSave={() => void saveExecution()}
        />
      )}
    </VStack>
  );
}

function ModeSelector({
  mode,
  active,
  disabled,
  onChange,
}: {
  mode: ExecutionMode;
  active: boolean;
  disabled: boolean;
  onChange: (mode: ExecutionMode) => void;
}) {
  const t = useLocale();
  return (
    <SegmentedControl
      size="sm"
      label={t('executionMode')}
      value={mode}
      isDisabled={disabled}
      onChange={(value) => {
        if (value === 'single' || value === 'team' || value === 'swarm') onChange(value);
      }}
    >
      <SegmentedControlItem label="Single" value="single" isDisabled={active && mode === 'swarm'} />
      <SegmentedControlItem label="Team" value="team" isDisabled={active && mode === 'swarm'} />
      <SegmentedControlItem label="Swarm" value="swarm" isDisabled={active && mode !== 'swarm'} />
    </SegmentedControl>
  );
}
