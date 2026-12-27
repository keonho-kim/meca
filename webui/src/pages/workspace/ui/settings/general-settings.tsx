// Purpose: Surface the theme and interface language beside the other preferences.
// Pattern: Immediate selection backed by the same owners as the toolbar controls.
// Usage: The general settings section is mounted only while selected.
// Related: webui/src/pages/workspace/ui/settings/theme-controls.tsx, webui/src/pages/workspace/ui/settings/use-language-preference.ts.

import { VStack } from '@astryxdesign/core/Layout';
import { RadioList, RadioListItem } from '@astryxdesign/core/RadioList';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { useLanguagePreference } from '@/pages/workspace/ui/settings/use-language-preference';
import { useAppearance } from '@/shared/config';
import { useLocale } from '@/shared/i18n';

export function GeneralSettings() {
  const t = useLocale();
  const { language, busy, choose, options } = useLanguagePreference();
  const theme = useAppearance((state) => state.theme);
  return (
    <VStack data-slot="settings-page" gap={6}>
      <VStack gap={3}>
        <PanelHeading title={t('theme')} />
        <RadioList
          label={t('theme')}
          isLabelHidden
          size="sm"
          controlClassName="meca-provider-grid"
          value={theme}
          onChange={(value) => {
            if (value === 'light' || value === 'dark' || value === 'system')
              useAppearance.getState().setTheme(value);
          }}
        >
          {(['system', 'light', 'dark'] as const).map((v) => (
            <RadioListItem key={v} value={v} label={t(v)} />
          ))}
        </RadioList>
      </VStack>
      <VStack gap={3}>
        <PanelHeading title={t('language')} />
        <RadioList
          size="sm"
          label={t('language')}
          isLabelHidden
          value={language}
          isDisabled={busy}
          controlClassName="meca-provider-grid"
          onChange={(value) => void choose(value)}
        >
          {options.map(({ value, locale, label }) => (
            <RadioListItem
              key={value}
              value={value}
              label={label}
              ref={(element) => {
                if (element) element.lang = locale;
              }}
            />
          ))}
        </RadioList>
      </VStack>
    </VStack>
  );
}
