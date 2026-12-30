// Purpose: Prepare each embedded interface catalog only when its language is first used.
// Pattern: Bounded immutable resources with one-time construction per supported language.
// Usage: Text and Format share at most eight process-owned catalogs; labels allocate only on load.
// Related: internal/locale/messages/, internal/locale/locale.go, internal/diagnostics/catalog/terminal.go.
package locale

import (
	"bytes"
	"embed"
	"encoding/json"
	"io/fs"
	"strings"
	"sync"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/message"
	"golang.org/x/text/message/catalog"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

//go:embed messages/*/*.json
var catalogFiles embed.FS

type phrase struct {
	Other string `json:"other"`
	One   string `json:"one,omitempty"`
}

type languageCatalog struct {
	text        map[string]string
	textFormats map[string]string
	printer     *message.Printer
}

type catalogResource struct {
	once  sync.Once
	value languageCatalog
}

var loadedCatalogs [languageCount]catalogResource
var englishSource = sync.OnceValue(func() map[string]phrase { return readCatalog(English) })

func (l Language) catalog() *languageCatalog {
	l = l.index()
	resource := &loadedCatalogs[l]
	resource.once.Do(func() { resource.value = compileCatalog(l) })
	return &resource.value
}

// Invalid embedded data is a programming error, rejected on first use and by catalog tests.
func readCatalog(l Language) map[string]phrase {
	entries := make(map[string]phrase)
	paths, err := fs.Glob(catalogFiles, "messages/"+string(languages[l].preference)+"/*.json")
	if err != nil || len(paths) == 0 {
		panic(diagcatalog.Text(diagcatalog.TerminalCatalogUnavailable, languages[l].preference, err))
	}
	for _, path := range paths {
		body, err := catalogFiles.ReadFile(path)
		if err != nil {
			panic(err)
		}
		var part map[string]phrase
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&part); err != nil {
			panic(fault.New(diagcatalog.Internal, diagcatalog.TerminalCatalogDecode, path, err))
		}
		for key, value := range part {
			if _, duplicate := entries[key]; duplicate || key == "" || value.Other == "" {
				panic(diagcatalog.Text(diagcatalog.TerminalCatalogDuplicate, path, key))
			}
			entries[key] = value
		}
	}
	return entries
}

func compileCatalog(l Language) languageCatalog {
	base := englishSource()
	source := base
	if l != English {
		source = readCatalog(l)
	}
	if len(source) != len(base) {
		panic(diagcatalog.Text(diagcatalog.TerminalCatalogIncomplete, languages[l].preference))
	}
	text := make(map[string]string, len(source))
	textFormats := make(map[string]string)
	tag := languages[l].tag
	builder := catalog.NewBuilder(catalog.Fallback(tag))
	for key := range base {
		value, exists := source[key]
		if !exists {
			panic(diagcatalog.Text(diagcatalog.TerminalMessageMissing, languages[l].preference, key))
		}
		text[key] = value.Other
		// String-only messages need no CLDR work. Preclassify the hot tool
		// captions to avoid the CLDR formatter's allocations during redraws.
		if value.One == "" && strings.Contains(value.Other, "%s") && !strings.Contains(strings.ReplaceAll(value.Other, "%s", ""), "%") {
			textFormats[key] = value.Other
		}
		var item catalog.Message = catalog.String(value.Other)
		if value.One != "" {
			item = plural.Selectf(1, "%d", plural.One, value.One, plural.Other, value.Other)
		}
		if err := builder.Set(tag, key, item); err != nil {
			panic(fault.New(diagcatalog.Internal, diagcatalog.TerminalMessageCompile, key, err))
		}
	}
	return languageCatalog{text: text, textFormats: textFormats, printer: message.NewPrinter(tag, message.Catalog(builder))}
}
