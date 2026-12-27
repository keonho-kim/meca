// Purpose: Share the terminal metric palette across web surfaces.
// Pattern: Astryx light and dark token pairs.
// Usage: Applied by the compiled MECA theme.
// Related: webui/src/app/styles/theme.ts, internal/tui/view/canvas.go.
const font = 'system-ui, -apple-system, BlinkMacSystemFont, sans-serif';
export const dashboardTokens = {
  localTokens: {
    '--meca-teal': ['#087368', '#53d1be'],
    '--meca-blue': ['#235eb3', '#83b1fb'],
    '--meca-violet': ['#754ab1', '#c1a0fa'],
    '--meca-amber': ['#915605', '#ffc36e'],
    '--meca-rose': ['#aa3857', '#ff91ad'],
    '--meca-run': ['#286395', '#8fc3f4'],
    '--meca-done': ['#10715f', '#6ed4b8'],
    '--meca-wait': ['#89530e', '#e9ba73'],
    '--meca-failed': ['#aa3941', '#ff979b'],
    '--meca-glass-surface': ['rgb(255 255 255 / 94%)', 'rgb(22 31 42 / 96%)'],
    '--meca-glass-filter': 'blur(18px) saturate(115%)',
    '--meca-glass-edge': [
      'inset 0 1px 0 rgb(255 255 255 / 94%), inset 0 0 0 1px rgb(20 27 40 / 8%)',
      'inset 0 1px 0 rgb(255 255 255 / 11%), inset 0 0 0 1px rgb(255 255 255 / 6%)',
    ],
    '--meca-glass-shadow': [
      '0 12px 28px -16px rgb(20 27 40 / 20%)',
      '0 16px 40px -20px rgb(0 0 0 / 65%)',
    ],
    '--meca-thinking-surface': ['rgb(235 238 242 / 70%)', 'rgb(31 34 41 / 84%)'],
    '--meca-thinking-ink': ['#606774', '#b4bac5'],
  },
  tokens: {
    '--font-family-body': font,
    '--font-family-heading': font,
    '--color-background-body': ['#f1f5f6', '#0d141c'],
    '--color-background-surface': ['#fbfdfd', '#11171f'],
    '--color-background-card': ['#ffffff', '#1a2430'],
    '--color-background-popover': ['#ffffff', '#1a2430'],
    '--color-background-muted': ['#eaf0f2', '#212c3b'],
    '--color-accent': ['#087368', '#53d1be'],
    '--color-text-accent': ['#087368', '#53d1be'],
    '--color-on-accent': ['#ffffff', '#16232d'],
    '--color-accent-muted': ['rgb(0 126 117 / 9%)', 'rgb(69 203 183 / 14%)'],
    '--color-text-primary': ['#16232d', '#eef0f5'],
    '--color-text-secondary': ['#536574', '#aabac8'],
    '--focus-outline-color': 'light-dark(#285ba2, #b6c7e2)',
    '--radius-chat': '1.125rem',
    '--shadow-low': '0 2px 12px light-dark(#0000000c, #00000040)',
    '--shadow-med': '0 12px 36px light-dark(#00000014, #00000070)',
  },
} satisfies Record<string, Record<string, string | [string, string]>>;
