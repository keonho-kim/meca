// Purpose: Define the supported persisted interface language choices.
// Pattern: Configuration value.
// Usage: Configuration loading and the language settings use case validate Language.
// Related: internal/config/settings.go, internal/commands/settings/language.go, internal/locale/preference.go.
package config

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Language string

const (
	LanguageAuto       Language = "auto"
	LanguageKorean     Language = "ko"
	LanguageEnglish    Language = "en"
	LanguageChinese    Language = "zh-CN"
	LanguageJapanese   Language = "ja"
	LanguageFrench     Language = "fr"
	LanguageGerman     Language = "de"
	LanguageSpanish    Language = "es"
	LanguagePortuguese Language = "pt-BR"
)

func (l Language) Check() error {
	switch l {
	case LanguageAuto, LanguageKorean, LanguageEnglish, LanguageChinese, LanguageJapanese,
		LanguageFrench, LanguageGerman, LanguageSpanish, LanguagePortuguese:
		return nil
	default:
		return faults.Errorf(diagcatalog.ConfigUnsupportedInterfaceLanguage, l)
	}
}
