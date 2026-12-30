// Purpose: Resolve the interface language from locale environment with native OS fallback.
// Pattern: Startup environment adapter with pure locale parsing.
// Usage: Resolve consults the host locale when the configured preference is auto.
// Related: internal/locale/system_darwin.go, internal/locale/system_other.go.
package locale

import (
	"strings"

	"golang.org/x/text/language"
)

func detect(getenv func(string) string, native func() string) Language {
	name := ""
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if name = strings.TrimSpace(getenv(key)); name != "" {
			break
		}
	}
	base := strings.ToLower(name)
	if i := strings.IndexAny(base, ".@"); i >= 0 {
		base = base[:i]
	}
	if base == "c" || base == "posix" {
		return English
	}
	if preferred := getenv("LANGUAGE"); preferred != "" {
		for _, candidate := range strings.Split(preferred, ":") {
			if lang, ok := parse(candidate); ok {
				return lang
			}
		}
	}
	if name != "" {
		lang, _ := parse(name)
		return lang
	}
	if native != nil {
		for _, candidate := range strings.Split(native(), ":") {
			if lang, ok := parse(candidate); ok {
				return lang
			}
		}
	}
	return English
}

func parse(name string) (Language, bool) {
	name = strings.TrimSpace(name)
	if i := strings.IndexAny(name, ".@"); i >= 0 {
		name = name[:i]
	}
	tag, err := language.Parse(strings.ReplaceAll(name, "_", "-"))
	if err != nil {
		return English, false
	}
	base, _ := tag.Base()
	for index, definition := range languages {
		supported, _ := definition.tag.Base()
		if base == supported {
			return Language(index), true
		}
	}
	return English, false
}
