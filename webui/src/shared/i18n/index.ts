// Purpose: Resolve typed app messages through the authoritative Astryx ICU translator.
// Pattern: Public presentation API.
// Usage: UI components share translation, locale choices and catalog activation here.
// Related: webui/src/shared/i18n/catalogs.ts, webui/src/shared/i18n/state.ts.
import { useTranslator } from '@astryxdesign/core/i18n';
import { useCallback } from 'react';
import type { CopyKey } from '@/shared/i18n/catalogs';

export type { CopyKey } from '@/shared/i18n/catalogs';
export { isCopyKey, loadCatalog } from '@/shared/i18n/catalogs';
export { languageCode, languages } from '@/shared/i18n/locales';
export { activateLanguage, useTranslationCatalog } from '@/shared/i18n/state';

export function useLocale() {
  const translate = useTranslator();
  return useCallback(
    (key: CopyKey, values?: Record<string, unknown>) => translate(`@meca.ui.${key}`, values),
    [translate]
  );
}
