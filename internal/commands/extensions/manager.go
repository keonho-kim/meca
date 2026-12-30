// Purpose: Offer missing tools once and service explicit native settings actions.
// Pattern: Local extension operations with one writer and no background worker.
// Usage: Native windows share one manager. Installation never replaces a running MECA.
// Related: internal/serverapi/ui_extensions.go, internal/desktop/shell/preferences.go.
package extensions

import (
	"context"
	"slices"
	"sync"

	"github.com/keonho-kim/meca/internal/tools/desktop"
	"github.com/keonho-kim/meca/internal/tools/desktop/vm"
)

type Manager struct {
	State  string
	Claim  func() (bool, error)
	writer sync.Mutex
}

type Response struct {
	Status
	Offer  bool     `json:"offer,omitempty"`
	Failed []string `json:"failed,omitempty"`
	Busy   bool     `json:"busy,omitempty"`
}

// Request is the native control contract. It carries no filesystem paths or URLs.
type Request struct {
	Action string   `json:"action"`
	Step   string   `json:"step"`
	Key    string   `json:"key"`
	Names  []string `json:"names"`
}

func (r Request) Valid() bool {
	if r.Action != "install" && r.Names != nil || r.Action != "vm" && (r.Step != "" || r.Key != "") {
		return false
	}
	switch r.Action {
	case "status", "welcome", "guide":
		return true
	case "install":
		return Valid(r.Names)
	case "vm":
		return vm.ValidAction(r.Step, r.Key)
	}
	return false
}

// Run serializes explicit effects while ordinary inventory reads remain independent.
func (m *Manager) Run(ctx context.Context, r Request) (Response, error) {
	switch r.Action {
	case "welcome":
		out := Response{Status: Inventory(m.State)}
		if m.Claim != nil && slices.ContainsFunc(out.Items, func(i Item) bool { return !i.Experimental && i.State == Missing }) {
			offer, err := m.Claim()
			if err != nil {
				return Response{}, err
			}
			out.Offer = offer
		}
		return out, nil
	case "status":
		return Response{Status: Inspect(ctx, m.State)}, nil
	}
	if !m.writer.TryLock() {
		return Response{Status: Inventory(m.State), Busy: true}, nil
	}
	defer m.writer.Unlock()
	var result Result
	var err error
	switch r.Action {
	case "install":
		// The UI retries failed selections without repeating successful ones.
		result, _ = Install(ctx, m.State, r.Names)
	case "guide":
		_, _, err = desktop.CheckAccess(ctx, m.State, true)
	case "vm":
		err = vm.Configure(ctx, m.State, r.Step, r.Key)
	}
	if err != nil {
		return Response{}, err
	}
	return Response{Status: Inspect(ctx, m.State), Failed: result.Failed}, nil
}
