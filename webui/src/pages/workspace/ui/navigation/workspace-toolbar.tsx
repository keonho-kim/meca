// Purpose: Present work-area tabs, mobile navigation, conversation search and language controls.
// Pattern: Astryx toolbar composition.
// Usage: WorkspaceShell supplies this as the working area's Layout header.
// Related: webui/src/pages/workspace/model/commands.ts, webui/src/pages/workspace/ui/workspace-page.tsx.

import { useAppShellMobile } from '@astryxdesign/core/AppShell';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { HStack } from '@astryxdesign/core/Layout';
import { Tab, TabList } from '@astryxdesign/core/TabList';
import { ToggleButton } from '@astryxdesign/core/ToggleButton';
import { Toolbar } from '@astryxdesign/core/Toolbar';
import { BookOpen, FolderOpen, MessageSquare, Network, PanelLeft } from 'lucide-react';
import type { Ref } from 'react';
import { view } from '@/pages/workspace/model/commands';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { LanguageMenu } from '@/pages/workspace/ui/navigation/language-menu';
import { useLocale } from '@/shared/i18n';
export function WorkspaceToolbar({
  searchSlot,
  board,
}: {
  searchSlot: Ref<HTMLDivElement>;
  board?: { visible: boolean; toggle: () => void };
}) {
  const t = useLocale(),
    mode = useWorkspaceStore((s) => s.mode),
    mobile = useAppShellMobile();
  return (
    <Toolbar
      data-testid="workspace-header"
      data-surface="workspace"
      label={t('workspaceView')}
      size="lg"
      startContent={
        mobile.isMobile ? (
          <IconButton
            label={t('open')}
            variant="ghost"
            icon={<Icon icon={PanelLeft} />}
            aria-expanded={mobile.isMobileNavOpen}
            aria-controls={mobile.mobileNavId}
            onClick={mobile.toggleMobileNav}
          />
        ) : undefined
      }
      endContent={
        <HStack gap={1} align="center">
          {board && (
            <ToggleButton
              isIconOnly
              size="sm"
              label={t('swarmBoard')}
              tooltip={t('boardKeys')}
              aria-keyshortcuts="F2 F3"
              icon={<Icon icon={Network} />}
              isPressed={board.visible}
              onPressedChange={board.toggle}
            />
          )}
          <HStack ref={searchSlot} gap={0} />
          <LanguageMenu />
        </HStack>
      }
      centerContent={
        <TabList
          value={mode}
          role="tablist"
          aria-label={t('workspaceView')}
          size="md"
          onChange={(value) => {
            if (value === 'chat' || value === 'files' || value === 'skills') view(value);
          }}
        >
          <Tab
            value="chat"
            id="meca-tab-chat"
            label={t('chat')}
            icon={<Icon icon={MessageSquare} />}
            panelId="meca-work-area"
            isLabelHidden={mobile.isMobile}
          />
          <Tab
            value="files"
            id="meca-tab-files"
            label={t('files')}
            icon={<Icon icon={FolderOpen} />}
            panelId="meca-work-area"
            isLabelHidden={mobile.isMobile}
          />
          <Tab
            value="skills"
            id="meca-tab-skills"
            label={t('skills')}
            icon={<Icon icon={BookOpen} />}
            panelId="meca-work-area"
            isLabelHidden={mobile.isMobile}
          />
        </TabList>
      }
    />
  );
}
