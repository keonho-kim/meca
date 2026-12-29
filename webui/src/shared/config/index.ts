// Purpose: Own appearance preferences and resolve the OS scheme through Astryx.
// Pattern: Zustand preference state with the official media-query hook.
// Usage: App theme and theme-selection controls share this owner.
// Related: webui/src/pages/workspace/ui/settings/theme-controls.tsx.

import { useMediaQuery } from '@astryxdesign/core/hooks';
import { create } from 'zustand';
export type Appearance = 'light' | 'dark' | 'system';
type Settings = {
  theme: Appearance;
  persist: (theme: Appearance) => void;
  setTheme: (theme: Appearance) => void;
};

export const useAppearance = create<Settings>((set, get) => {
  let theme: Appearance = 'light';
  try {
    const value = localStorage.getItem('meca.theme');
    if (value === 'dark' || value === 'system') theme = value;
  } catch {
    /* Browser storage may be disabled. */
  }
  return {
    theme,
    persist(next) {
      try {
        localStorage.setItem('meca.theme', next);
      } catch {
        /* Preferences are optional. */
      }
    },
    setTheme(next) {
      const state = get();
      if (next === state.theme) return;
      set({ theme: next });
      state.persist(next);
    },
  };
});
export function useResolvedTheme(preference: Appearance): 'light' | 'dark' {
  const dark = useMediaQuery('(prefers-color-scheme: dark)');
  return preference === 'system' ? (dark ? 'dark' : 'light') : preference;
}
