// Purpose: Define the dashboard surfaces and accents through Astryx's public theme contract.
// Pattern: Extension of the official neutral theme.
// Usage: The build compiles this descriptor; HTML loads its CSS and main imports its module.
// Related: webui/src/app/main.tsx, webui/src/app/styles/layout-theme.ts, docs/development.md.

import { defineTheme } from '@astryxdesign/core/theme';
import { neutralTheme } from '@astryxdesign/theme-neutral/built';
import { dashboardTokens } from '@/app/styles/dashboard-tokens';
import { layoutComponents } from '@/app/styles/layout-theme';
import { settingsComponents } from '@/app/styles/settings-theme';

const font = 'system-ui, -apple-system, BlinkMacSystemFont, sans-serif';
const toolSurface = {
  borderWidth: '0',
  boxShadow: 'none',
  width: '100%',
  minWidth: '0',
};
export const mecaTheme = defineTheme({
  name: 'meca',
  extends: neutralTheme,
  typography: {
    body: { family: 'system-ui', fallbacks: font },
    heading: { family: 'system-ui', fallbacks: font },
  },
  motion: { fast: 130, medium: 220, slow: 360, ratio: 0.8, character: 'crisp' },
  localTokens: dashboardTokens.localTokens,
  tokens: dashboardTokens.tokens,
  adaptations: {
    rules: [
      {
        when: { pointer: 'coarse' },
        value: {
          components: {
            'collapsible-trigger': { base: { minHeight: 'var(--spacing-12)' } },
          },
        },
      },
      {
        when: { motion: 'reduce' },
        value: {
          components: {
            button: { 'variant:attachment': { transitionDuration: '0ms' } },
            dialog: { base: { animationName: 'none' } },
          },
        },
      },
    ],
  },
  components: {
    ...layoutComponents,
    ...settingsComponents,
    'trigger-menu': {
      base: {
        width: 'min(28rem, calc(100vw - var(--spacing-8)))',
        minWidth: '0',
        maxHeight: 'min(40dvh, calc(var(--spacing-12) * 5))',
        overflowX: 'hidden',
        overflowY: 'auto',
        scrollbarWidth: 'thin',
      },
    },
    center: {
      base: {
        ...layoutComponents.center.base,
        ':is([data-surface="startup"])': {
          backgroundImage:
            'linear-gradient(145deg, var(--color-background-surface), var(--color-background-body))',
        },
      },
    },
    kbd: {
      base: {
        ':is([data-slot="send-hint"])': {
          '--color-text-primary': 'currentColor',
          '--color-neutral': 'color-mix(in srgb, currentColor 12%, transparent)',
          '--color-border-emphasized': 'color-mix(in srgb, currentColor 30%, transparent)',
        },
      },
    },
    stack: {
      base: {
        ...layoutComponents.stack.base,
        ':is([data-surface="startup"])': {
          backgroundColor: 'var(--meca-glass-surface)',
          WebkitBackdropFilter: 'var(--meca-glass-filter)',
          backdropFilter: 'var(--meca-glass-filter)',
          borderRadius: 'var(--radius-container)',
          boxShadow: 'var(--meca-glass-edge), var(--meca-glass-shadow)',
        },
      },
    },
    'collapsible-trigger': { base: { minHeight: 'var(--size-element-md)' } },
    collapsible: {
      base: {
        minWidth: '0',
        '--meca-disclosure-surface': 'transparent',
        '--meca-disclosure-padding': '0',
        ':is([data-tone="tool"], [data-tone="request"], [data-tone="thinking"])': {
          backgroundColor: 'var(--meca-disclosure-surface)',
          padding: 'var(--meca-disclosure-padding)',
        },
        ':is([data-tone="tool"], [data-tone="request"])': toolSurface,
        ':is([data-tone="thinking"])': {
          '--meca-disclosure-surface': 'var(--meca-thinking-surface)',
          borderRadius: 'var(--radius-container)',
          '--meca-disclosure-padding': 'var(--spacing-4)',
          '--color-text-primary': 'var(--meca-thinking-ink)',
          '--color-text-secondary': 'var(--meca-thinking-ink)',
          width: '100%',
          maxWidth: '100%',
          overflowWrap: 'anywhere',
        },
        ':is([data-slot="tool-disclosure"])': { flexGrow: '1' },
      },
    },
    'scrollable-area': {
      base: {
        minWidth: '0',
        ':is([data-slot="tool-request-content"])': {
          maxHeight: 'min(40dvh, calc(var(--spacing-8) * 10))',
          backgroundColor: 'var(--color-background-surface)',
        },
      },
    },
    markdown: {
      base: {
        fontSize: 'var(--text-body-size)',
        lineHeight: '1.7',
        ':is([data-tone="thinking"])': {
          '--color-text-primary': 'var(--color-text-secondary)',
        },
      },
    },
    button: {
      ...layoutComponents.button,
      'variant:image-remove': {
        position: 'absolute',
        top: 'var(--spacing-1)',
        right: 'var(--spacing-1)',
        height: 'var(--spacing-6)',
        width: 'var(--spacing-6)',
        minWidth: 'var(--spacing-6)',
        borderRadius: 'var(--radius-full)',
        backgroundColor: 'var(--color-overlay)',
        color: 'var(--color-on-dark)',
      },
      'variant:attachment': {
        backgroundColor: 'transparent',
        color: 'var(--color-icon-primary)',
        transitionProperty: 'transform',
        transitionDuration: 'var(--duration-medium)',
        transitionTimingFunction: 'var(--ease-standard)',
        ':is([aria-expanded="true"])': { transform: 'rotate(90deg)' },
      },
    },
    'app-shell': { base: { backgroundColor: 'var(--color-background-body)' } },
    'side-nav': {
      base: {
        backgroundColor: 'var(--color-background-body)',
        borderInlineEnd: 'var(--border-width) solid var(--color-border)',
      },
    },
    dialog: {
      base: {
        animationName: 'meca-dialog-enter',
        animationDuration: 'var(--duration-medium)',
        animationTimingFunction: 'var(--ease-entrance)',
        backgroundColor: 'var(--color-background-card)',
        WebkitBackdropFilter: 'none',
        backdropFilter: 'none',
        boxShadow: 'var(--shadow-high)',
      },
    },
    drawer: {
      base: {
        backgroundColor: 'var(--color-background-card)',
        WebkitBackdropFilter: 'none',
        backdropFilter: 'none',
      },
    },
    'alert-dialog': {
      base: {
        backgroundColor: 'var(--color-background-card)',
        WebkitBackdropFilter: 'none',
        backdropFilter: 'none',
      },
    },
    lightbox: {
      base: {
        backgroundColor: 'var(--color-on-light)',
        backdropFilter: 'none',
        '::backdrop': { backdropFilter: 'none' },
      },
    },
    'dropdown-menu': {
      base: {
        backgroundColor: 'var(--color-background-popover)',
        WebkitBackdropFilter: 'none',
        backdropFilter: 'none',
        boxShadow: 'var(--meca-glass-edge), var(--shadow-med)',
      },
    },
    popover: {
      base: {
        backgroundColor: 'var(--color-background-popover)',
        WebkitBackdropFilter: 'none',
        backdropFilter: 'none',
        boxShadow: 'var(--meca-glass-edge), var(--shadow-med)',
      },
    },
    'chat-message-list': {
      base: { width: '100%', minWidth: '0', maxWidth: '100%' },
    },
    'chat-composer': {
      base: {
        borderRadius: 'var(--radius-chat)',
        border: 'var(--border-width) solid var(--color-border-emphasized)',
        ':focus-within': {
          borderColor: 'var(--meca-teal)',
          boxShadow: '0 0 0 var(--spacing-0-5) var(--color-accent-muted), var(--meca-glass-shadow)',
        },
        WebkitBackdropFilter: 'var(--meca-glass-filter)',
        backdropFilter: 'var(--meca-glass-filter)',
        backgroundColor: 'var(--meca-glass-surface)',
        boxShadow: 'var(--meca-glass-shadow)',
      },
    },
    toolbar: {
      base: {
        ...layoutComponents.toolbar.base,
        ':is([data-surface="workspace"])': {
          backgroundColor: 'var(--meca-glass-surface)',
          WebkitBackdropFilter: 'var(--meca-glass-filter)',
          backdropFilter: 'var(--meca-glass-filter)',
          borderBlockEnd: 'var(--border-width) solid var(--color-border)',
          paddingBlock: 'var(--spacing-2)',
          paddingInline: 'clamp(var(--spacing-1), 1.5vw, var(--spacing-5))',
        },
      },
    },
    'chat-tool-calls': {
      base: {
        width: '100%',
        minWidth: '0',
        marginBlockStart: '0',
        backgroundColor: 'transparent',
        '--color-overlay-hover': 'transparent',
        textDecorationLine: 'underline',
        textDecorationColor: 'var(--color-border-emphasized)',
        textUnderlineOffset: '0.25em',
        textDecorationThickness: 'var(--border-width)',
      },
    },
    carousel: {
      base: {
        alignSelf: 'flex-start',
        maxWidth: '100%',
        paddingBlock: 'var(--spacing-2)',
        backgroundColor: 'var(--color-background-popover)',
        borderRadius: 'var(--radius-container)',
        boxShadow: 'var(--shadow-low)',
        WebkitBackdropFilter: 'var(--meca-glass-filter)',
        backdropFilter: 'var(--meca-glass-filter)',
      },
    },
  },
});
