// Purpose: Own shared content sizing, text flow and workspace slot constraints.
// Pattern: Public Astryx component theme extensions.
// Usage: The MECA theme merges these rules with its materials and motion.
// Related: webui/src/app/styles/theme.ts, webui/src/app/styles/content.css.
import {
  settingsButton,
  settingsLayout,
  settingsStack,
  settingsText,
} from '@/app/styles/settings-theme';
import { usageStack, usageText } from '@/app/styles/usage-theme';
import { workspaceButton, workspaceStack, workspaceText } from '@/app/styles/workspace-theme';
export const layoutComponents = {
  center: {
    base: {
      minWidth: '0',
      ':is([data-slot="message-window"])': { flex: '1 1 0%', minHeight: '0', position: 'relative' },
    },
  },
  stack: {
    base: {
      ...settingsStack,
      ...workspaceStack,
      ...usageStack,
      minWidth: '0',
      ':is([data-content="inline-value"])': { whiteSpace: 'normal', overflowWrap: 'anywhere' },
      ':is([data-slot="transcript"])': { maxWidth: '100%', overflowWrap: 'anywhere' },
      ':is([data-slot="swarm-frame"])': {
        flexShrink: '0',
        maxHeight: 'min(56%, max(8rem, calc(100% - 18rem)))',
        minHeight: '0',
      },
      ':is([data-surface="swarm"])': {
        '--color-accent': 'var(--meca-run)',
        '--color-accent-muted': 'color-mix(in srgb, var(--meca-run) 8%, transparent)',
        '--color-neutral': 'color-mix(in srgb, var(--meca-run) 8%, transparent)',
        minHeight: '0',
        overflowWrap: 'anywhere',
        border: 'var(--border-width) solid var(--color-border)',
        borderRadius: 'var(--radius-container)',
      },
      ':is([data-slot="swarm-body"])': { minHeight: '0', flex: '1 1 auto' },
      ':is([data-slot="swarm-roster"], [data-slot="swarm-log"])': {
        // Eight compact rows per list on tall displays. Short lists size to content.
        flex: '0 1 calc(8 * var(--spacing-8) + 7 * var(--spacing-0-5))',
        minHeight: '0',
        maxHeight: 'max-content',
      },
      ':is([data-slot="swarm-roster"])': { marginBlockEnd: 'var(--spacing-2)' },
      ':is([data-slot="swarm-section"])': {
        borderTop: '1px solid var(--color-border)',
        flexShrink: '0',
      },
      ':is([data-slot="swarm-column"])': { flexShrink: '0', whiteSpace: 'nowrap' },
      ':is([data-slot="swarm-value"])': { flex: '1 1 0%' },
      ':is([data-slot="swarm-detail"])': { borderInlineStart: '2px solid var(--meca-run)' },
      ':is([data-slot="swarm-summary"])': { flexShrink: '0' },
      ':is([data-swarm-status="running"])': { '--color-text-primary': 'var(--meca-run)' },
      ':is([data-swarm-status="completed"])': { '--color-text-primary': 'var(--meca-done)' },
      ':is([data-swarm-status="blocked"])': { '--color-text-primary': 'var(--meca-wait)' },
      ':is([data-swarm-status="failed"])': { '--color-text-primary': 'var(--meca-failed)' },
      ':is([data-slot="document-title"])': {
        flexGrow: '1',
        flexBasis: 'calc(var(--spacing-12) * 4)',
      },
      ':is([data-slot="actions"])': { marginInlineStart: 'auto' },
      ':is([data-slot="file-suffix"])': { alignSelf: 'center', flexShrink: '0' },
      ':is([data-slot="breadcrumb-trail"])': { position: 'relative' },
      ':is([data-slot="breadcrumb-part"])': { flexShrink: '0' },
      ':is([data-slot="breadcrumb-measure"])': {
        position: 'absolute',
        visibility: 'hidden',
        pointerEvents: 'none',
        height: '0',
        overflow: 'hidden',
        width: 'max-content',
      },
      ':is([data-virtual-spacer])': { flexShrink: '0' },
      ':is([data-inline-contained])': { contain: 'inline-size' },
    },
  },
  text: {
    base: {
      ...settingsText,
      ...workspaceText,
      ...usageText,
      minWidth: '0',
      ':is([data-content="inline-value"])': { whiteSpace: 'normal', overflowWrap: 'anywhere' },
      ':is([data-content="literal"])': { whiteSpace: 'pre-wrap', overflowWrap: 'break-word' },
      ':is([data-content="value"])': { overflowWrap: 'break-word' },
      ':is([data-content="path"])': { wordBreak: 'break-all' },
      ':is([data-content="label"])': {
        whiteSpace: 'normal',
        overflowWrap: 'break-word',
        textAlign: 'start',
      },
      ':is([data-slot="region-title"])': { flexGrow: '1' },
    },
  },
  heading: {
    base: {
      minWidth: '0',
      ':is([data-slot="usage-heading"])': {
        fontSize: 'clamp(1.25rem, 2vw, 1.75rem)',
        lineHeight: '1.35',
      },
      ':is([data-slot="task-title"])': {
        fontSize: 'clamp(1.5rem, 3.1vw, 2.625rem)',
        lineHeight: '1.25',
        letterSpacing: '-0.035em',
        wordBreak: 'keep-all',
        overflowWrap: 'anywhere',
      },
      ':is([data-visibility="accessible"])': {
        position: 'absolute',
        width: '1px',
        height: '1px',
        padding: '0',
        margin: '-1px',
        overflow: 'hidden',
        clip: 'rect(0, 0, 0, 0)',
        whiteSpace: 'nowrap',
        borderWidth: '0',
      },
    },
  },
  layout: {
    base: {
      ...settingsLayout,
      minWidth: '0',
      ':is([data-surface="document"])': { maxWidth: '100%' },
    },
  },
  'layout-content': {
    base: { minWidth: '0', ':is([data-editable-preview="true"])': { cursor: 'text' } },
  },
  toolbar: { base: { minWidth: '0' } },
  breadcrumbs: { base: { minWidth: '0', width: '100%' } },
  'breadcrumb-item': { base: { minWidth: '0' } },
  'chat-message': { base: { minWidth: '0', width: '100%' } },
  'chat-system-message': { base: { minWidth: '0' } },
  'chat-tokenized-text': {
    base: { minWidth: '0', whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' },
  },
  'chat-layout': {
    base: {
      minWidth: '0',
      width: '100%',
      height: '100%',
      ':is([data-landing="true"])': { height: 'auto', maxHeight: '100%' },
    },
  },
  list: { base: { ':is([data-virtual-list])': { gap: '0' } } },
  button: {
    base: {
      ...settingsButton,
      ...workspaceButton,
      ':is([data-action="reference"]):not([data-variant="image-remove"])': {
        maxWidth: '100%',
        height: 'auto',
      },
      ':is([data-file-entry])': {
        flexGrow: '1',
        minWidth: '0',
        justifyContent: 'flex-start',
        cursor: 'grab',
      },
      ':is([data-slot="form-action"])': { flexShrink: '0' },
    },
  },
  icon: {
    base: {
      ':is([data-brand="wordmark"])': {
        display: 'block',
        height: 'auto',
        width: '15rem',
        maxWidth: '100%',
      },
    },
  },
};
