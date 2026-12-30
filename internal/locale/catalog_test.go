// Purpose: Verify every localized printf message preserves argument contracts and literal values.
// Pattern: Catalog authoring contract tests across supported languages.
// Usage: go test ./internal/locale -run TestCatalogArguments.
// Related: internal/locale/catalog.go, internal/locale/messages/.
package locale

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestCatalogArguments(t *testing.T) {
	placeholders := regexp.MustCompile(`%(?:\[[0-9]+\])?[sd]`)
	signature := func(text string) []string {
		var kinds []string
		for _, token := range placeholders.FindAllString(text, -1) {
			kinds = append(kinds, token[len(token)-1:])
		}
		sort.Strings(kinds)
		return kinds
	}
	for language := Korean; language < languageCount; language++ {
		localized := readCatalog(language)
		for key, source := range englishSource() {
			entry := localized[key]
			for _, text := range []string{entry.Other, entry.One} {
				if text != "" && !reflect.DeepEqual(signature(text), signature(source.Other)) {
					t.Errorf("%s %q changed printf arguments", languages[language].preference, key)
				}
			}
			tokens := placeholders.FindAllString(source.Other, -1)
			if len(tokens) == 0 {
				continue
			}
			for _, count := range []int{1, 1234} {
				args := make([]any, len(tokens))
				var literals []string
				for index, token := range tokens {
					args[index] = count
					if strings.HasSuffix(token, "s") {
						literal := fmt.Sprintf("literal-%d 中文%%q", index)
						args[index] = literal
						literals = append(literals, literal)
					}
				}
				actual := language.Format(key, args...)
				if strings.Contains(actual, "%!") {
					t.Errorf("%s %q: %s", languages[language].preference, key, actual)
				}
				for _, literal := range literals {
					if !strings.Contains(actual, literal) {
						t.Errorf("%s %q changed a literal argument", languages[language].preference, key)
					}
				}
			}
		}
	}
}
