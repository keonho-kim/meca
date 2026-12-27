// Purpose: Keep usage KPIs legible on small screens and independent of the current appearance.
// Pattern: Public Astryx stack and text slot rules.
// Usage: The workspace layout theme composes these into its slot maps.
// Related: webui/src/pages/workspace/ui/usage/usage-dashboard.tsx.
const gridLine = 'var(--color-border) 0 var(--border-width), transparent var(--border-width) 50%';
export const usageStack = {
  ':is([data-slot="usage-plot"])': { flex: '1 1 0%', minWidth: '0' },
  ':is([data-slot="usage-plot"][aria-hidden])': {
    backgroundImage: `repeating-linear-gradient(to bottom, ${gridLine})`,
    backgroundPosition: 'center',
    backgroundRepeat: 'no-repeat',
    backgroundSize: '100% 92%',
  },
  ':is([data-slot="usage-day"])': { position: 'relative', flex: '1 1 0%', minWidth: '0' },
  ':is([data-slot="usage-bar"])': {
    position: 'absolute',
    bottom: '4%',
    left: '22%',
    width: '56%',
    height: '92%',
    flexDirection: 'column-reverse',
  },
  ':is([data-slot="usage-line"])': {
    position: 'absolute',
    left: '50%',
    bottom: '0',
    width: '100%',
    pointerEvents: 'none',
  },
  ':is([data-slot="usage-level"])': {
    position: 'absolute',
    left: '50%',
    bottom: '0',
    pointerEvents: 'none',
  },
  ':is([data-slot="usage-segment"])': {
    '--stroke-core': 'calc(var(--border-width) / 2)',
    '--stroke-edge': 'calc(var(--stroke-core) * 3)',
    minHeight: 'var(--spacing-0-5)',
    backgroundImage:
      'linear-gradient(to bottom right, transparent calc(50% - var(--stroke-edge)), var(--meca-blue) calc(50% - var(--stroke-core)) calc(50% + var(--stroke-core)), transparent calc(50% + var(--stroke-edge)))',
  },
  ':is([data-slot="usage-segment"][data-slope="down"])': { transform: 'scaleY(-1)' },
  ':is([data-slot="usage-segment"][data-slope="flat"])': {
    transform: 'translateY(-50%)',
    backgroundColor: 'var(--meca-blue)',
  },
  ':is([data-series="teal"])': { '--usage-fill': 'var(--meca-teal)' },
  ':is([data-series="violet"])': { '--usage-fill': 'var(--meca-violet)' },
  ':is([data-series="amber"])': { '--usage-fill': 'var(--meca-amber)' },
  ':is([data-series="rose"])': { '--usage-fill': 'var(--meca-rose)' },
  ':is([data-slot="usage-fill"])': {
    backgroundColor: 'var(--usage-fill, var(--color-text-secondary))',
  },
  ':is([data-slot="usage-dot"])': {
    position: 'absolute',
    top: '0',
    transform: 'translate(-50%, -50%)',
    backgroundColor: 'var(--meca-blue)',
    width: 'var(--spacing-1-5)',
    height: 'var(--spacing-1-5)',
    borderRadius: 'var(--radius-full)',
  },
  ':is([data-slot="usage-swatch"])': {
    backgroundColor: 'var(--usage-fill, var(--color-text-secondary))',
    width: 'var(--spacing-2)',
    height: 'var(--spacing-2)',
    borderRadius: 'var(--spacing-0-5)',
  },
  ':is([data-slot="usage-share"])': {
    backgroundColor: 'var(--color-background-muted)',
    height: 'var(--spacing-1)',
    overflow: 'hidden',
    borderRadius: 'var(--radius-full)',
  },
  ':is([data-slot="usage-axis"])': { flex: '0 0 3.5rem' },
  ':is([data-slot="usage-name"])': { flex: '1 1 10rem', overflowWrap: 'anywhere' },
};
export const usageText = {
  ':is([data-slot="usage-value"])': {
    overflowWrap: 'anywhere',
    fontVariantNumeric: 'tabular-nums',
  },
};
