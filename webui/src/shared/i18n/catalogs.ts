// Purpose: Load complete app and Astryx catalogs together for the active interface locale.
// Pattern: Bounded module loader with failed-load retry.
// Usage: Translation activation and the language menu prepare catalogs here.
// Related: webui/src/shared/i18n/state.ts, webui/src/shared/i18n/messages/.
import type { ProviderMessagesByLocale, RuntimeCatalog } from '@astryxdesign/core/i18n';
import type { InterfaceLocale } from '@/shared/i18n/locales';
import english from '@/shared/i18n/messages/en.json';

export type CopyKey = keyof typeof english;
export function isCopyKey(key: string): key is CopyKey {
  return Object.hasOwn(english, key);
}
type InterfaceMessages = Record<keyof typeof english, string>;
export interface LocaleCatalog {
  locale: InterfaceLocale;
  messages: ProviderMessagesByLocale;
}

function catalog(
  locale: InterfaceLocale,
  copy: InterfaceMessages,
  core: RuntimeCatalog = {}
): LocaleCatalog {
  const messages = Object.fromEntries(
    Object.entries(copy).map(([key, value]) => [
      key.startsWith('@astryx.') ? key : `@meca.ui.${key}`,
      value,
    ])
  );
  return { locale, messages: { [locale]: { ...core, ...messages } } };
}

export const englishCatalog = catalog('en', english);
// Only the eight supported module graphs can be retained; the page owns their lifetime.
const loaded = new Map<InterfaceLocale, Promise<LocaleCatalog>>([
  ['en', Promise.resolve(englishCatalog)],
]);

async function load(locale: InterfaceLocale): Promise<LocaleCatalog> {
  switch (locale) {
    case 'en':
      return englishCatalog;
    case 'ko-KR': {
      const [app, core] = await Promise.all([
        import('@/shared/i18n/messages/ko.json'),
        import('@astryxdesign/core/locales/ko-KR.generated.js'),
      ]);
      return catalog(locale, app.default, core.default);
    }
    case 'zh-CN': {
      const [app, core] = await Promise.all([
        import('@/shared/i18n/messages/zh-CN.json'),
        import('@astryxdesign/core/locales/zh-CN.generated.js'),
      ]);
      return catalog(locale, app.default, core.default);
    }
    case 'ja-JP': {
      const [app, core] = await Promise.all([
        import('@/shared/i18n/messages/ja.json'),
        import('@astryxdesign/core/locales/ja-JP.generated.js'),
      ]);
      return catalog(locale, app.default, core.default);
    }
    case 'fr-FR': {
      const [app, core] = await Promise.all([
        import('@/shared/i18n/messages/fr.json'),
        import('@astryxdesign/core/locales/fr-FR.generated.js'),
      ]);
      return catalog(locale, app.default, core.default);
    }
    case 'de-DE': {
      const [app, core] = await Promise.all([
        import('@/shared/i18n/messages/de.json'),
        import('@astryxdesign/core/locales/de-DE.generated.js'),
      ]);
      return catalog(locale, app.default, core.default);
    }
    case 'es-ES': {
      const [app, core] = await Promise.all([
        import('@/shared/i18n/messages/es.json'),
        import('@astryxdesign/core/locales/es-ES.generated.js'),
      ]);
      return catalog(locale, app.default, core.default);
    }
    case 'pt-BR': {
      const [app, core] = await Promise.all([
        import('@/shared/i18n/messages/pt-BR.json'),
        import('@astryxdesign/core/locales/pt-BR.generated.js'),
      ]);
      return catalog(locale, app.default, core.default);
    }
  }
}

export function loadCatalog(locale: InterfaceLocale) {
  const previous = loaded.get(locale);
  if (previous) return previous;
  const pending = load(locale).catch((error) => {
    loaded.delete(locale);
    throw error;
  });
  loaded.set(locale, pending);
  return pending;
}
