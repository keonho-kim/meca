// Purpose: Keep old explicit model bindings isolated without accepting unknown schemas.
// Pattern: Storage boundary contract test.
// Usage: go test ./internal/storage/sqlite -run TestStoredSelection.
// Related: internal/storage/sqlite/selection.go, internal/provider/selection/validate.go.
package sqlite

import (
	"testing"

	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestStoredSelection(t *testing.T) {
	store, err := newTestStore(t)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, id := t.Context(), store.Session().ID
	write := func(body string) {
		t.Helper()
		if _, err := store.db.ExecContext(ctx, "UPDATE sessions SET selection=? WHERE id=?", []byte(body), id); err != nil {
			t.Fatal(err)
		}
	}
	const retired = `{"model":"alias","connection":{"kind":"retired","id":"old","credential_ref":"private"}}`
	write(retired)
	selected, err := store.Selection(ctx, id)
	if err != nil || selected.InheritsDefault() || selected.Model != "" || selected.Connection.CredentialRef != "" {
		t.Fatal("retired binding must require reselection", err)
	}
	if err := store.SaveSelection(ctx, id, selected); err == nil {
		t.Fatal("unavailable selection saved")
	}

	const invalid = `{"model":"alias","connection":{"kind":"retired","id":"old"},"unexpected":true}`
	write(invalid)
	if _, err := store.Selection(ctx, id); err == nil {
		t.Fatal("unknown stored field accepted")
	}
	var retained string
	if err := store.db.QueryRowContext(ctx, "SELECT selection FROM sessions WHERE id=?", id).Scan(&retained); err != nil || retained != invalid {
		t.Fatal("unsupported selection was modified", err)
	}
	conn, err := connection.New(connection.VLLM, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSelection(ctx, id, connection.Selection{Connection: conn, Model: "new"}); err != nil {
		t.Fatal(err)
	}
}
