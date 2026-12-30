// Purpose: Present all settings destinations in a persistent list or compact selector.
// Pattern: One ordered navigation model across breakpoints.
// Usage: Settings owns the selected section and its pending changes.
// Related: webui/src/pages/workspace/ui/settings/settings.tsx, webui/src/pages/workspace/model/types.ts.

import { Icon } from '@astryxdesign/core/Icon';
import { List, ListItem } from '@astryxdesign/core/List';
import { Selector } from '@astryxdesign/core/Selector';
import { Text } from '@astryxdesign/core/Text';
import { Cpu, MonitorCog, Play, Plug, Puzzle } from 'lucide-react';
import { useServerSession } from '@/entities/server-session';
import type { SettingsTab } from '@/pages/workspace/model/types';
import { useLocale } from '@/shared/i18n';

const destinations = [
  { id: 'model', icon: Cpu },
  { id: 'execution', icon: Play },
  { id: 'extensions', icon: Puzzle },
  { id: 'mcp', icon: Plug },
  { id: 'general', icon: MonitorCog },
] as const;

export function SettingsNavigation({
  compact = false,
  tab,
  onChange,
}: {
  compact?: boolean;
  tab: SettingsTab;
  onChange: (value: SettingsTab) => void;
}) {
  const t = useLocale();
  const native = useServerSession((s) => s.desktopTheme !== null);
  const sections = native ? destinations : destinations.filter((item) => item.id !== 'extensions');
  if (compact)
    return (
      <Selector
        label={t('settingsSection')}
        isLabelHidden
        width="100%"
        value={tab}
        options={sections.map(({ id, icon }) => ({
          value: id,
          label: t(id),
          icon: <Icon icon={icon} />,
        }))}
        onChange={(value) => {
          const section = sections.find((item) => item.id === value);
          if (section) onChange(section.id);
        }}
      />
    );
  return (
    <List aria-label={t('settings')}>
      {sections.map(({ id, icon }) => (
        <ListItem
          key={id}
          label={
            <Text
              weight={tab === id ? 'semibold' : 'normal'}
              color={tab === id ? 'accent' : 'primary'}
            >
              {t(id)}
            </Text>
          }
          startContent={<Icon icon={icon} />}
          isSelected={tab === id}
          onClick={() => onChange(id)}
        />
      ))}
    </List>
  );
}
