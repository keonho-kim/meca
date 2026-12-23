// Purpose: Commit global model choices without opening or mutating a conversation.
// Pattern: Shared configuration transaction.
// Usage: CLI and server validate the model before calling SaveDefault.
// Related: internal/commands/modelchange/commit.go, internal/config/update.go.
package modelchange

import (
	"context"
	"strings"

	"github.com/keonho-kim/meca/internal/config"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/redaction"
)

func ParseCredential(value string) (string, error) {
	if len(value) > redaction.MaxCredentialBytes || strings.ContainsAny(value, "\r\n\x00") {
		return "", faults.New(diagcatalog.InvalidArgument, diagcatalog.ServerInvalidCredential)
	}
	return strings.Trim(value, " \t"), nil
}

func ConfiguredSelection(model *config.SavedModel) (connection.Selection, error) {
	if model == nil {
		return connection.Selection{}, nil
	}
	return model.Selection()
}

func SameSettings(a, b connection.Selection) bool {
	return equalExternal(a.External, b.External) && a.Model == b.Model && a.Connection.ID == b.Connection.ID &&
		a.Connection.CredentialRef == b.Connection.CredentialRef && a.Effort() == b.Effort() &&
		(a.Thinking == b.Thinking || a.Thinking != nil && b.Thinking != nil && *a.Thinking == *b.Thinking)
}

func equalExternal(a, b *connection.ExternalRef) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// SaveDefault rejects stale edits if another writer changed the model during discovery.
func SaveDefault(ctx context.Context, vault CredentialWriter, current, requested connection.Selection, key string,
	update func(context.Context, func(*config.Config)) (config.Config, error),
) (connection.Selection, config.Config, error) {
	selected, err := BindCredential(ctx, vault, current, requested, key)
	if err != nil {
		return connection.Selection{}, config.Config{}, err
	}
	var conflict bool
	next, err := update(ctx, func(latest *config.Config) {
		actual, err := ConfiguredSelection(latest.Model)
		if err != nil || !SameSettings(actual, current) {
			conflict = true
			return
		}
		latest.Model = config.RememberModel(selected)
	})
	if err == nil && conflict {
		err = faults.New(diagcatalog.Conflict, diagcatalog.ModelConfigConflict)
	}
	return selected, next, err
}
