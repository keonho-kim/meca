// Purpose: Give navigation, the conversation and draft a common dashboard rhythm.
// Pattern: Scoped Astryx slots over the light and dark theme.
// Usage: Composed by layout-theme.ts alongside model and usage panels.
// Related: webui/src/pages/workspace/ui/chat/empty-chat.tsx, webui/src/app/styles/dashboard-tokens.ts.
export const workspaceStack = {
  ':is([data-slot="usage-page"])': {
    maxWidth: '66rem',
    marginInline: 'auto',
    padding: 'clamp(var(--spacing-3), 3vw, var(--spacing-8))',
    overflowWrap: 'anywhere',
  },
  ':is([data-slot="workspace-identity"])': {
    minWidth: '0',
    overflow: 'hidden',
    maxWidth: 'clamp(7rem, 17vw, 23rem)',
  },
  ':is([data-slot="recent-chats"])': { marginBlockStart: 'var(--spacing-3)' },
  ':is([data-slot="launch-title"])': {
    width: '100%',
    minWidth: '0',
    paddingInline: 'clamp(var(--spacing-3), 2.2vw, var(--spacing-8))',
    paddingBlockEnd: 'var(--spacing-2)',
  },
  ':is([data-slot="launch-rule"])': {
    height: 'var(--border-width)',
    flex: '1 1 auto',
    borderBlockEnd: 'var(--border-width) solid var(--color-border)',
  },
  ':is([data-slot="sidebar-tools"])': {
    borderBlockStart: 'var(--border-width) solid var(--color-border)',
    paddingBlockStart: 'var(--spacing-2)',
  },
  ':is([data-slot="dashboard-footer"])': {
    minWidth: '0',
    overflowWrap: 'anywhere',
    color: 'var(--color-text-secondary)',
  },
  ':is([data-slot="status-mode"])': {
    flexShrink: '0',
  },
  ':is([data-slot="status-metrics"])': { minWidth: '0', flex: '1 1 auto' },
  ':is([data-slot="composer-frame"])': {
    marginInline: 'auto',
    minWidth: '0',
    paddingInline: 'clamp(0rem, calc(5vw - 2rem), var(--spacing-4))',
    paddingBlock: 'var(--spacing-2)',
    gap: 'var(--spacing-2)',
  },
  ':is([data-slot="section-line"])': {
    width: '100%',
    borderBlockEnd: 'var(--border-width) solid var(--color-border)',
    paddingBlockEnd: 'var(--spacing-2)',
  },
} as const;
export const workspaceText = {
  ':is([data-slot="launch-brand"])': {
    '--color-text-primary': 'var(--meca-teal)',
    letterSpacing: '0.08em',
  },
  ':is([data-slot="sidebar-label"])': {
    letterSpacing: '0.06em',
    color: 'var(--color-text-secondary)',
  },
  ':is([data-slot="session-time"])': {
    fontVariantNumeric: 'tabular-nums',
    whiteSpace: 'nowrap',
    flexShrink: '0',
  },
  ':is([data-slot="status-stat"])': {
    whiteSpace: 'nowrap',
    fontVariantNumeric: 'tabular-nums',
  },
} as const;
export const workspaceButton = {
  ':is([data-variant="ghost"][data-action="recent-chat"])': {
    justifyContent: 'flex-start',
    paddingInline: 'var(--spacing-1)',
    fontWeight: 'normal',
  },
  ':is([data-variant="ghost"][data-action="workspace-new"])': {
    justifyContent: 'flex-start',
    width: '100%',
  },
  ':is([data-variant="ghost"][data-action="model-pick"])': {
    maxWidth: 'clamp(9.75rem, 32vw, 21rem)',
    minWidth: '0',
  },
} as const;
