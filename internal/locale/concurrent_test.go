// Purpose: Verify simultaneous view and history formatting share safely initialized catalogs.
// Pattern: Concurrent presentation contract with explicit worker ownership.
// Usage: go test -race ./internal/locale -run TestConcurrentCatalogUse -count=1.
// Related: internal/locale/catalog.go, internal/tui/session/language_save.go.
package locale

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentCatalogUse(t *testing.T) {
	start := make(chan struct{})
	failures := make(chan error, int(languageCount)*2)
	var workers sync.WaitGroup
	for lang := Korean; lang < languageCount; lang++ {
		for range 2 {
			workers.Go(func() {
				<-start
				for range 10 {
					label := lang.Text("Interface language")
					formatted := lang.Format("Created %d directories", 1)
					if label == "" || formatted == "" || strings.Contains(formatted, "%!") {
						failures <- fmt.Errorf("%s: invalid concurrent catalog output", languages[lang].preference)
						return
					}
				}
			})
		}
	}
	close(start)
	workers.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
}
