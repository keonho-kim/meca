// Purpose: Own browser-only appearance preferences and resolve the OS scheme through Astryx.
// Pattern: Zustand preference state with the official media-query hook.
// Usage: App theme and theme-selection controls share this owner.
// Related: webui/src/pages/workspace/ui/settings/theme-controls.tsx.

import { useMediaQuery } from '@astryxdesign/core/hooks';
import { create } from 'zustand';
export type Appearance = 'light' | 'dark' | 'system';
export const useAppearance = create<{ theme: Appearance; setTheme: (theme: Appearance) => void }>(
  (set) => {
    let theme: Appearance = 'light';
    try {
      const value = localStorage.getItem('meca.theme');
      if (value === 'dark' || value === 'system') theme = value;
    } catch {
      /* Browser storage may be disabled. */
    }
    return {
      theme,
      setTheme: (theme) => {
        try {
          localStorage.setItem('meca.theme', theme);
        } catch {
          /* Preferences are optional. */
        }
        set({ theme });
      },
    };
  }
);
export function useResolvedTheme(preference: Appearance): 'light' | 'dark' {
  const dark = useMediaQuery('(prefers-color-scheme: dark)');
  return preference === 'system' ? (dark ? 'dark' : 'light') : preference;
}
