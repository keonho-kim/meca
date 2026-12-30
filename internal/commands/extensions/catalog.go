// Purpose: Describe the local platform's optional tools once for every installer.
// Pattern: Ordered catalog with prerequisites before dependents.
// Usage: Validate flags and native requests before running any installer.
// Related: internal/commands/extensions/extensions.go, cmd/meca/install_picker.go.
package extensions

import "github.com/keonho-kim/meca/internal/tools/desktop/vm"

const (
	Browser = "browser"
	Desktop = "desktop"
	MacOSVM = "macos-vm"
)

type Item struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Description  string `json:"description"`
	State        string `json:"state"`
	Requires     string `json:"requires,omitempty"`
	Experimental bool   `json:"experimental,omitempty"`
}

var browserItem = Item{ID: Browser, Label: "Agent Browser", Description: "extWeb"}

func catalog() []Item {
	items := []Item{
		browserItem,
		{ID: Desktop, Label: "Agent Desktop", Description: "extApp"},
	}
	if vm.Supported {
		items = append(items, Item{ID: MacOSVM, Label: "macOS VM", Description: "extVM", Requires: Desktop, Experimental: true})
	}
	return items
}

// Resolve keeps the draft separate from implied choices. Selecting both a
// dependency and its dependent is valid and installs the dependency once.
func Resolve(names []string) []string {
	items := catalog()
	selected := make(map[string]bool, len(names))
	for _, name := range names {
		if selected[name] {
			return nil
		}
		selected[name] = true
	}
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		if selected[item.ID] && item.Requires != "" {
			selected[item.Requires] = true
		}
	}
	var plan []string
	for _, item := range items {
		if selected[item.ID] {
			plan = append(plan, item.ID)
		}
	}
	if len(plan) != len(selected) {
		return nil
	}
	return plan
}

func Valid(names []string) bool { return len(Resolve(names)) > 0 }
