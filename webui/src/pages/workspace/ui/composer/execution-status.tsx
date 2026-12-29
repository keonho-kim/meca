// Purpose: Show the current mode beside memory use and live conversation measurements.
// Pattern: Isolated status subscriber with terminal-event refresh of durable totals.
// Usage: The chat composer mounts this below the input.
// Related: internal/commands/server/session_usage.go, webui/src/pages/workspace/ui/chat/format-statistics.ts.

import { useMediaQuery } from '@astryxdesign/core/hooks';
import { Icon } from '@astryxdesign/core/Icon';
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { HStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { useQuery } from '@tanstack/react-query';
import { Network, UserRound, UsersRound } from 'lucide-react';
import { useEffect, useState } from 'react';
import { stateOptions } from '@/pages/workspace/api/queries';
import { executionMode } from '@/pages/workspace/model/commands';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { activeTask } from '@/pages/workspace/model/task-state';
import { duration, measurementFormatters } from '@/pages/workspace/ui/chat/format-statistics';
import { call } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

export function ExecutionStatus({ target }: { target: Target }) {
  const t = useLocale();
  const compact = useMediaQuery('(max-width: 540px), (max-height: 490px)');
  const { throughput, tokenSummary, contextSummary, memory } = measurementFormatters(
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
  const speed = stale ? '' : throughput(stats?.tps);
  const average = throughput(stats?.averageTps);
  const resident = Number(resources.data?.residentBytes ?? 0);
  const mode = { single: 'Single', team: 'Team', swarm: 'Swarm' }[executionMode(data)];
  const bytes = Number(stats?.receivedBytes ?? 0);
  const elapsed = task
    ? duration(Number.isFinite(started) ? now - started : Number(stats?.elapsedMillis ?? 0))
    : '';
  const [inTokens, outTokens, cost] = tokenSummary(totals, t);
  const rateLabel = speed || (average ? `${t('averageRate')} ${average}` : task ? '— tok/s' : '');

  const modeIcon = { single: UserRound, team: UsersRound, swarm: Network }[executionMode(data)];
  const metrics = [
    elapsed && `${t('elapsed')} ${elapsed}`,
    !compact &&
      task &&
      bytes > 0 &&
      (bytes < 1024 ? `↓ ${bytes} B` : `↓ ${(bytes / 1024).toFixed(1)} KiB`),
    target.session && contextSummary(stats),
    target.session && !compact && `Σ ${inTokens}`,
    target.session && !compact && outTokens,
    cost,
    !compact &&
      totals?.measuredInput === totals?.input &&
      Number(totals?.input) > 0 &&
      `${t('cacheHitRate')} ${((100 * Number(totals?.cacheRead ?? 0)) / Number(totals?.input)).toFixed(1)}%`,
    (!compact || !task) && rateLabel,
  ];
  return (
    <HStack
      data-slot="dashboard-footer"
      width="100%"
      gap={2}
      align="center"
      role="group"
      aria-label={t('executionInfo')}
      aria-description={t('conversationUsage')}
      data-testid="execution-status"
    >
      <HStack gap={1} align="center" data-slot="status-mode">
        <Icon icon={modeIcon} size="xsm" color="accent" />
        <Text type="supporting" weight="semibold">
          {mode}
        </Text>
        {!compact && resident > 0 && (
          <Text type="supporting" hasTabularNumbers color="secondary">
            {' '}
            · {t('memory')} {memory(resident)}
          </Text>
        )}
      </HStack>
      <HStack data-slot="status-metrics" align="center" gap={2} wrap="wrap">
        {metrics.map((text, i) =>
          text ? (
            <Text
              key={i}
              type="supporting"
              data-slot="status-stat"
              color="secondary"
              hasTabularNumbers
            >
              {text}
            </Text>
          ) : null
        )}
      </HStack>
    </HStack>
  );
}
