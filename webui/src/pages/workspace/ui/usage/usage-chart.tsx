// Purpose: Keep token and cost charts on identical date and value axes.
// Pattern: Responsive SVG frame with a shared grid and theme-aware strokes.
// Usage: UsageTrends renders one chart per metric with equivalent textual details.
// Related: webui/src/pages/workspace/ui/usage/usage-trends.tsx.
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import type { ReactNode } from 'react';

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
        <VStack data-slot="usage-plot">
          <svg
            aria-hidden="true"
            width="100%"
            height="6rem"
            viewBox="0 0 100 100"
            preserveAspectRatio="none"
          >
            {[4, 50, 96].map((y) => (
              <line
                key={y}
                x1="0"
                x2="100"
                y1={y}
                y2={y}
                stroke="var(--color-border)"
                vectorEffect="non-scaling-stroke"
              />
            ))}
            {children}
          </svg>
        </VStack>
      </HStack>
    </VStack>
  );
}
