// Purpose: Resolve persisted interface choices into supported BCP 47 catalog locales.
// Pattern: Presentation locale policy.
// Usage: Translation loading and the language menu share these choices.
// Related: internal/config/language.go, webui/src/shared/i18n/catalogs.ts.
export const languages = [
  { value: 'en', locale: 'en', label: 'English' },
  { value: 'ko', locale: 'ko-KR', label: '한국어' },
  { value: 'zh-CN', locale: 'zh-CN', label: '简体中文' },
  { value: 'ja', locale: 'ja-JP', label: '日本語' },
  { value: 'fr', locale: 'fr-FR', label: 'Français' },
  { value: 'de', locale: 'de-DE', label: 'Deutsch' },
  { value: 'es', locale: 'es-ES', label: 'Español' },
  { value: 'pt-BR', locale: 'pt-BR', label: 'Português (Brasil)' },
] as const;

export type InterfaceLocale = (typeof languages)[number]['locale'];

export function languageCode(value: string, preferences?: readonly string[]): InterfaceLocale {
  if (value !== 'auto') return languages.find((entry) => entry.value === value)?.locale ?? 'en';
  const preferred =
    preferences ??
    (typeof window === 'undefined'
      ? []
      : navigator.languages.length
        ? navigator.languages
        : [navigator.language]);
  for (const candidate of preferred) {
    try {
      const language = new Intl.Locale(candidate).language;
      const match = languages.find((entry) => new Intl.Locale(entry.locale).language === language);
      if (match) return match.locale;
    } catch {
      // An unsupported or malformed browser preference must not prevent startup.
    }
  }
  return 'en';
}
