// Purpose: Show the current mode beside memory use and live conversation measurements.
// Pattern: Isolated status subscriber with terminal-event refresh of durable totals.
// Usage: The chat composer mounts this below the input.
// Related: internal/commands/server/session_usage.go, webui/src/pages/workspace/ui/chat/format-statistics.ts.
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { HStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { Tooltip } from '@astryxdesign/core/Tooltip';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { stateOptions } from '@/pages/workspace/api/queries';
import { executionMode } from '@/pages/workspace/model/commands';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { activeTask } from '@/pages/workspace/model/task-state';
import { duration, measurementFormatters } from '@/pages/workspace/ui/chat/format-statistics';
import { call } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

export function ExecutionStatus({
  target,
  details = false,
}: {
  target: Target;
  details?: boolean;
}) {
  const t = useLocale();
  const { throughput, tokenSummary, usageDetails, memory, costAmount } = measurementFormatters(
    useAstryxLocale()
  );
  const task = useWorkspaceStore((s) => activeTask(target, s.tasks));
  const latest = useWorkspaceStore((s) => s.statistics);
  const { data } = useQuery({
    ...stateOptions(target),
    enabled: !!target.session,
    select: ({ team, swarm, execution }) => ({ team, swarm, execution }),
  });
  const usage = useQuery({
    queryKey: ['session-usage', target.workspace, target.session],
    enabled: !!target.session,
    staleTime: Infinity,
    queryFn: async ({ signal }) =>
      (await call(target.workspace, { sessionUsage: { sessionId: target.session } }, signal)).usage,
  });
  const resources = useQuery({
    queryKey: ['resources'],
    enabled: !!target.workspace,
    staleTime: 30000,
    refetchInterval: task ? 30000 : false,
    queryFn: async ({ signal }) => (await call('', { resources: {} }, signal)).resources,
  });
  const execution = data?.execution;
  const started =
    task && execution?.taskId === task.id ? Date.parse(execution.startedAt ?? '') : NaN;
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!Number.isFinite(started)) return;
    setNow(Date.now());
    const timer = setInterval(() => {
      if (!document.hidden) setNow(Date.now());
    }, 1000);
    return () => clearInterval(timer);
  }, [started]);
  const stats =
    latest ?? (task && task.id === execution?.taskId ? execution.statistics : undefined);
  const totals = task ? (stats?.sessionUsage ?? usage.data) : usage.data;
  const [expired, setExpired] = useState<typeof stats>();
  useEffect(() => {
    if (!task || stats?.tps == null) return;
    const timeout = setTimeout(() => setExpired(stats), 2000);
    return () => clearTimeout(timeout);
  }, [stats, task]);
  const stale = !!task && expired === stats;
  const speed = stale ? '' : throughput(stats);
  const rate = (tps: unknown) => (typeof tps === 'number' ? throughput({ tps }) : '');
  const average = rate(stats?.averageTps);
  const combined = stale ? '' : rate(stats?.throughputTps);
  const sessionRate = rate(totals?.sessionTps);
  const resident = Number(resources.data?.residentBytes ?? 0);
  const mode = { single: 'Single', team: 'Team', swarm: 'Swarm' }[executionMode(data)];
  const bytes = Number(stats?.receivedBytes ?? 0);
  const summary = [
    task
      ? `${t('elapsed')} ${duration(Number.isFinite(started) ? now - started : Number(stats?.elapsedMillis ?? 0))}`
      : '',
    task && bytes > 0
      ? '↓ ' + (bytes < 1024 ? String(bytes) + ' B' : (bytes / 1024).toFixed(1) + ' KiB')
      : '',
    ...tokenSummary(totals, t),
    ...(details
      ? (totals?.costs ?? []).map(
          (row) =>
            `${row.provider} · ${row.model}  ${costAmount(Number(row.usd ?? 0), row.estimated)}`
        )
      : []),
    ...(details ? usageDetails(totals, t) : []),
    totals?.input && details
      ? `Cache ↓ ${totals.measuredInput === totals.input ? (totals.cacheRead ?? '0') : '—'}`
      : totals?.cacheRead
        ? `Cache ↓ ${totals.cacheRead}`
        : '',
    totals?.cacheWrite ? `Cache ↑ ${totals.cacheWrite}` : '',
    speed || (average ? `${t('averageRate')} ${average}` : task ? '— tok/s' : ''),
    task && stats?.pendingUsage ? `${t('pendingUsage')} ${stats.pendingUsage}` : '',
    details && stats?.modelWaitMillis ? `${t('modelQueue')} ${stats.modelWaitMillis} ms` : '',
    details && stats?.preparationMillis ? `${t('requestPrep')} ${stats.preparationMillis} ms` : '',
    details && combined ? `${t('totalThroughput')} ${combined}` : '',
    details && sessionRate ? `${t('sessionTPS')} ${sessionRate}` : '',
    details && task ? `${t('activeCalls')} ${stats?.activeCalls ?? 0}` : '',
    details && stats?.firstOutputMillis != null ? `TTFT ${stats.firstOutputMillis} ms` : '',
  ].filter(Boolean);
  return (
    <Tooltip content={t('conversationUsage')}>
      <HStack
        gap={details ? 5 : 3}
        align="center"
        wrap="wrap"
        role="group"
        aria-label={t('executionInfo')}
        data-testid="execution-status"
        data-content="inline-value"
      >
        <HStack align="center" gap={2}>
          <Text type="supporting" size="base" weight="medium">
            {mode}
          </Text>
          {resident > 0 && (
            <Text type="supporting" size="base" hasTabularNumbers color="secondary">
              {t('memory')} {memory(resident)}
            </Text>
          )}
        </HStack>
        {summary.map((value, index) => (
          <Text
            key={index}
            type="supporting"
            size="base"
            hasTabularNumbers
            color="secondary"
            data-content="inline-value"
          >
            {value}
          </Text>
        ))}
      </HStack>
    </Tooltip>
  );
}
