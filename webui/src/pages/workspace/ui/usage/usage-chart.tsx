// Purpose: Keep token and cost charts on identical date and value axes.
// Pattern: Shared grid and equal-width day columns with theme-aware marks.
// Usage: UsageTrends renders one chart per metric with equivalent textual details.
// Related: webui/src/pages/workspace/ui/usage/usage-trends.tsx.
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { Tooltip } from '@astryxdesign/core/Tooltip';
import { type ReactNode, useRef } from 'react';

export function Chart({
  label,
  total,
  max,
  children,
}: {
  label: string;
  total: string;
  max: string;
  children: ReactNode;
}) {
  return (
    <VStack gap={1}>
      <HStack justify="between" align="center" gap={1} wrap="wrap">
        <Text type="supporting" color="secondary">
          {label}
        </Text>
        <Text type="label" weight="semibold" hasTabularNumbers>
          {total}
        </Text>
      </HStack>
      <HStack gap={2}>
        <VStack data-slot="usage-axis" height="6rem" justify="between" align="end">
          <Text type="supporting" color="secondary" hasTabularNumbers>
            {max}
          </Text>
          <Text type="supporting" color="secondary" hasTabularNumbers>
            0
          </Text>
        </VStack>
        <HStack data-slot="usage-plot" aria-hidden="true" height="6rem" gap={0}>
          {children}
        </HStack>
      </HStack>
    </VStack>
  );
}

export function DayColumn({ title, children }: { title: string; children: ReactNode }) {
  const anchor = useRef<HTMLElement>(null);
  return (
    <HStack data-slot="usage-day" ref={anchor} justify="center">
      {children}
      <Tooltip anchorRef={anchor} content={title} touchTrigger="tap" />
    </HStack>
  );
}

// A diagonal across two adjacent levels scales with the column width.
// Center a horizontal stroke on the same level when the totals match.
export function LinePoint({ level, next, title }: { level: number; next?: number; title: string }) {
  const delta = (next ?? level) - level;
  const top = Math.max(level, next ?? level);
  return (
    <DayColumn title={title}>
      {next !== undefined && (
        <VStack data-slot="usage-line" height={`${top}%`}>
          <HStack
            data-slot="usage-segment"
            data-slope={delta === 0 ? 'flat' : delta > 0 ? 'up' : 'down'}
            height={`${(Math.abs(delta) / top) * 100}%`}
          />
        </VStack>
      )}
      <VStack data-slot="usage-level" height={`${level}%`}>
        <HStack data-slot="usage-dot" />
      </VStack>
    </DayColumn>
  );
}
