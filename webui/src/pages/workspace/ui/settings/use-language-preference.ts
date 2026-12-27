// Purpose: Apply a server language only after its local catalog and write succeed.
// Pattern: Shared language mutation for the toolbar and settings.
// Usage: Consumers supply a built-in option, including the system preference.
// Related: webui/src/pages/workspace/ui/navigation/language-menu.tsx.
import { useLocale as useAstryxLocale } from '@astryxdesign/core/i18n';
import { useRef, useState } from 'react';
import {
  dismissNotice,
  reportError,
  setServerLanguage,
  useServerSession,
} from '@/entities/server-session';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import { call, queries } from '@/shared/api';
import { languageCode, languages, loadCatalog, useLocale } from '@/shared/i18n';
import { ApiError, failure } from '@/shared/lib/errors';

export function useLanguagePreference() {
  const t = useLocale();
  const language = useServerSession((state) => state.language);
  const locale = useAstryxLocale();
  const target = useWorkspaceStore((state) => state.selection);
  const pending = useRef(false);
  const [busy, setBusy] = useState(false);
  const choose = async (value: string) => {
    if (pending.current || !['auto', ...languages.map((entry) => entry.value)].includes(value))
      return;
    if (value === language && languageCode(value) === locale) return;
    pending.current = true;
    setBusy(true);
    try {
      try {
        await loadCatalog(languageCode(value));
      } catch {
        throw failure('locale_load');
      }
      await call(target.workspace, { setSettings: { language: value } });
      setServerLanguage(value);
      const notice = useServerSession.getState().notice;
      if (notice instanceof ApiError && notice.code === 'locale_load' && !notice.rejected)
        dismissNotice();
      void queries.invalidateQueries({ queryKey: ['capabilities'] });
    } catch (error) {
      reportError(error);
    } finally {
      pending.current = false;
      setBusy(false);
    }
  };
  const options = [{ value: 'auto', locale, label: t('system') }, ...languages];
  return { language, busy, choose, options };
}
