// Purpose: Own the supported interface languages, native names and formatting locales.
// Pattern: Immutable presentation choices.
// Usage: Preference resolution, catalog loading and the language menu share this table.
// Related: internal/config/language.go, internal/locale/preference.go, internal/tui/session/language.go.
package locale

import (
	"golang.org/x/text/language"

	"github.com/keonho-kim/meca/internal/config"
)

type Language uint8

const (
	Korean Language = iota
	English
	Chinese
	Japanese
	French
	German
	Spanish
	Portuguese
	languageCount
)

type languageDefinition struct {
	preference config.Language
	name       string
	tag        language.Tag
}

var languages = [languageCount]languageDefinition{
	Korean:     {config.LanguageKorean, "한국어", language.Korean},
	English:    {config.LanguageEnglish, "English", language.English},
	Chinese:    {config.LanguageChinese, "简体中文", language.SimplifiedChinese},
	Japanese:   {config.LanguageJapanese, "日本語", language.Japanese},
	French:     {config.LanguageFrench, "Français", language.French},
	German:     {config.LanguageGerman, "Deutsch", language.German},
	Spanish:    {config.LanguageSpanish, "Español", language.Spanish},
	Portuguese: {config.LanguagePortuguese, "Português (Brasil)", language.BrazilianPortuguese},
}

type Choice struct {
	Value config.Language
	Label string
}

// Choices returns menu-owned values; callers cannot mutate the language policy.
func Choices() []Choice {
	choices := []Choice{{config.LanguageAuto, "System default"}}
	for _, definition := range languages {
		choices = append(choices, Choice{definition.preference, definition.name})
	}
	return choices
}

func (l Language) index() Language {
	if l >= languageCount {
		return English
	}
	return l
}
