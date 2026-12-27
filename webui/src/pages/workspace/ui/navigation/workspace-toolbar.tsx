// Purpose: Present work-area tabs, mobile navigation, conversation search and language controls.
// Pattern: Astryx toolbar composition.
// Usage: WorkspaceShell supplies this as the working area's Layout header.
// Related: webui/src/pages/workspace/model/commands.ts, webui/src/pages/workspace/ui/workspace-page.tsx.

import { useAppShellMobile } from '@astryxdesign/core/AppShell';
import { useMediaQuery } from '@astryxdesign/core/hooks';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { HStack } from '@astryxdesign/core/Layout';
import { Tab, TabList } from '@astryxdesign/core/TabList';
import { ToggleButton } from '@astryxdesign/core/ToggleButton';
import { Toolbar } from '@astryxdesign/core/Toolbar';
import {
  BookOpen,
  ChartNoAxesCombined,
  FolderOpen,
  MessageSquare,
  Network,
  PanelLeft,
} from 'lucide-react';
import type { Ref } from 'react';
import { view } from '@/pages/workspace/model/commands';
import type { Target } from '@/pages/workspace/model/store';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { LanguageMenu } from '@/pages/workspace/ui/navigation/language-menu';
import { WorkspaceHeading } from '@/pages/workspace/ui/navigation/workspace-heading';
import type { WorkspaceJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
export function WorkspaceToolbar({
  target,
  workspaces,
  searchSlot,
  board,
}: {
  target: Target;
  workspaces: WorkspaceJson[];
  searchSlot: Ref<HTMLDivElement>;
  board?: { visible: boolean; toggle: () => void };
}) {
  const t = useLocale(),
    mode = useWorkspaceStore((s) => s.mode),
    mobile = useAppShellMobile();
  const compactTabs = useMediaQuery('(max-width: 950px)');
  const slim = useMediaQuery('(max-width: 560px)');
  return (
    <Toolbar
      data-testid="workspace-header"
      data-surface="workspace"
      label={t('workspaceView')}
      size={slim ? 'sm' : 'md'}
      startContent={
        <HStack align="center" gap={2}>
          {mobile.isMobile && (
            <IconButton
              label={t('open')}
              variant="ghost"
              icon={<Icon icon={PanelLeft} />}
              aria-expanded={mobile.isMobileNavOpen}
              aria-controls={mobile.mobileNavId}
              onClick={mobile.toggleMobileNav}
            />
          )}
          <WorkspaceHeading target={target} workspaces={workspaces} mode={mode} compact={slim} />
        </HStack>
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
          size={slim ? 'sm' : 'md'}
          onChange={(value) => {
            if (value === 'chat' || value === 'files' || value === 'skills' || value === 'usage')
              view(value);
          }}
        >
          <Tab
            value="chat"
            id="meca-tab-chat"
            label={t('chat')}
            icon={<Icon icon={MessageSquare} />}
            panelId="meca-work-area"
            isLabelHidden={compactTabs}
          />
          <Tab
            value="files"
            id="meca-tab-files"
            label={t('files')}
            icon={<Icon icon={FolderOpen} />}
            panelId="meca-work-area"
            isLabelHidden={compactTabs}
          />
          <Tab
            value="skills"
            id="meca-tab-skills"
            label={t('skills')}
            icon={<Icon icon={BookOpen} />}
            panelId="meca-work-area"
            isLabelHidden={compactTabs}
          />
          <Tab
            value="usage"
            id="meca-tab-usage"
            label={t('usageTab')}
            icon={<Icon icon={ChartNoAxesCombined} />}
            panelId="meca-work-area"
            isLabelHidden={compactTabs}
          />
        </TabList>
      }
    />
  );
}
