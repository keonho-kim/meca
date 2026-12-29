// Purpose: Resolve one saved conversation's model and preserve its inheritance decision.
// Pattern: Read-only session policy shared by CLI, TUI and server.
// Usage: Read the saved selection before opening any provider connection.
// Related: internal/config/model.go, internal/commands/server/request_model.go.
package conversation

import (
	"context"

	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/setup"
)

type SelectionReader interface {
	Selection(context.Context, string) (connection.Selection, error)
}

func Selection(ctx context.Context, store SelectionReader, id string, defaultModel *config.SavedModel) (connection.Selection, bool, error) {
	saved, err := store.Selection(ctx, id)
	if err != nil {
		return connection.Selection{}, false, err
	}
	selected, err := defaultModel.Resolve(saved)
	return selected, saved.InheritsDefault(), err
}

func ModelDefaults(cfg config.Config) setup.Defaults {
	return setup.Defaults{ContextLength: cfg.ContextLength, Thinking: cfg.Thinking}
}
