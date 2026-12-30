// Purpose: Change the global interface language from a compact work-area toolbar menu.
// Pattern: Astryx action menu with one owned settings write.
// Usage: WorkspaceToolbar and !language open this same control.
// Related: webui/src/pages/workspace/model/composer/commands.ts, webui/src/entities/server-session/model/session.ts.

import { DropdownMenu, DropdownMenuItem } from '@astryxdesign/core/DropdownMenu';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { Tooltip } from '@astryxdesign/core/Tooltip';
import { Languages } from 'lucide-react';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { useLanguagePreference } from '@/pages/workspace/ui/settings/use-language-preference';
import { useLocale } from '@/shared/i18n';

export function LanguageMenu() {
  const t = useLocale();
  const open = useWorkspaceStore((state) => state.languageMenu);
  const { language, busy, choose, options } = useLanguagePreference();
  return (
    <DropdownMenu
      presentation="popover"
      alignment="end"
      menuWidth={192}
      isMenuOpen={open}
      onOpenChange={(value) => useWorkspaceStore.getState().set({ languageMenu: value })}
      renderTrigger={(props) => (
        <Tooltip content={t('language')}>
          <IconButton
            {...props}
            label={t('language')}
            variant="ghost"
            icon={<Icon icon={Languages} />}
          />
        </Tooltip>
      )}
    >
      {options.map(({ value, locale, label }) => (
        <DropdownMenuItem
          key={value}
          label={label}
          ref={(element) => {
            // Astryx exposes its row ref rather than a lang prop.
            if (element) element.lang = locale;
          }}
          aria-current={value === language ? 'true' : undefined}
          endContent={value === language ? <Icon icon="check" size="sm" /> : undefined}
          isDisabled={busy}
          onClick={() => {
            void choose(value);
          }}
        />
      ))}
    </DropdownMenu>
  );
}
