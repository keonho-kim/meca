// Purpose: Separate settings sections and emphasize the selected choice.
// Pattern: Scoped public Astryx theme slots for model and preference controls.
// Usage: Spread these entries into MECA's shared component theme.
// Related: webui/src/app/styles/theme.ts, webui/src/pages/workspace/ui/settings/settings.tsx.
export const settingsLayout = {
  ':is([data-slot="settings-shell"])': {
    height: 'min(86dvh, 48rem)',
  },
};
export const settingsStack = {
  ':is([data-slot="settings-page"])': {
    minWidth: '0',
    overflowWrap: 'anywhere',
    padding: 'clamp(var(--spacing-3), 3vw, var(--spacing-6))',
  },
  ':is([data-slot="settings-rule"])': {
    height: 'var(--border-width)',
    flex: '1 1 auto',
    borderBlockEnd: 'var(--border-width) solid var(--color-border)',
  },
  ':is([data-slot="settings-footer"]):not(:empty)': {
    borderBlockStart: 'var(--border-width) solid var(--color-border)',
  },
};
export const settingsText = {
  ':is([data-slot="settings-title"])': { overflowWrap: 'anywhere' },
};
export const settingsButton = {
  ':is([data-slot="settings-action"])': { maxWidth: '100%', whiteSpace: 'normal' },
};
export const settingsComponents = {
  'radio-indicator': {
    base: {
      ':is(.meca-provider-grid *)': {
        width: 'var(--spacing-4)',
        height: 'var(--spacing-4)',
        alignSelf: 'center',
      },
    },
  },
  'radio-list': {
    base: {
      ':is(.meca-provider-grid)': {
        display: 'grid',
        gridTemplateColumns: 'repeat(auto-fit, minmax(min(100%, 8.5rem), 1fr))',
        gap: 'var(--spacing-2)',
      },
    },
  },
  'radio-list-item': {
    base: {
      ':is(.meca-provider-grid *)': {
        padding: 'var(--spacing-2)',
        minWidth: '0',
        borderRadius: 'var(--radius-element)',
        border: 'var(--border-width) solid var(--color-border)',
      },
      ':is(.meca-provider-grid [data-selected])': {
        borderColor: 'var(--color-accent)',
        backgroundColor: 'var(--color-accent-muted)',
      },
    },
  },
};
