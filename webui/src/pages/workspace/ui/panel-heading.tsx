// Purpose: Separate sections with a heading and quiet divider.
// Pattern: A semantic heading and a flexible rule within a single line.
// Usage: Workspace panels and settings share the same hierarchy.
// Related: webui/src/app/styles/settings-theme.ts.
import { HStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';

export function PanelHeading({ title }: { title: string }) {
  return (
    <HStack gap={3} align="center">
      <Text as="h2" data-slot="settings-title" weight="semibold">
        {title}
      </Text>
      <HStack data-slot="settings-rule" aria-hidden="true" />
    </HStack>
  );
}
