// Purpose: Keep usage KPIs legible on small screens and independent of the current appearance.
// Pattern: Public Astryx stack and text slot rules.
// Usage: The workspace layout theme composes these into its slot maps.
// Related: webui/src/pages/workspace/ui/usage/usage-dashboard.tsx.
export const usageStack = {
  ':is([data-slot="usage-plot"])': { flex: '1 1 0%', minWidth: '0' },
  ':is([data-slot="usage-axis"])': { flex: '0 0 3.5rem' },
  ':is([data-slot="usage-name"])': { flex: '1 1 10rem', overflowWrap: 'anywhere' },
};
export const usageText = {
  ':is([data-slot="usage-value"])': {
    overflowWrap: 'anywhere',
    fontVariantNumeric: 'tabular-nums',
  },
};
