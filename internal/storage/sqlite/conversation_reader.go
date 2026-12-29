// Purpose: Reuse one read-only SQLite connection across independent session database files.
// Pattern: Scoped I/O adapter.
// Usage: Each catalog worker owns and closes one reader; no session records are copied.
// Related: internal/storage/sqlite/conversation_scan.go, internal/storage/sqlite/session.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/platform"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

type conversationResult struct {
	conversation sessionstate.Conversation
	updated      time.Time
	previewed    bool
}

type conversationReader struct {
	db *sql.DB
}

func openConversationReader(ctx context.Context) (*conversationReader, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &conversationReader{}, nil
}

func (r *conversationReader) open(ctx context.Context) error {
	if r.db != nil {
		return nil
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return err
	}
	// This reader is private to one scan worker. Keep one connection for
	// ATTACH, including any bounded payload reads against the attached file.
	db.SetMaxOpenConns(1)
	r.db = db
	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout=5000"); err != nil {
		return errors.Join(err, r.Close())
	}
	return nil
}

func (r *conversationReader) Close() error {
	if r.db == nil {
		return nil
	}
	err := r.db.Close()
	r.db = nil
	return err
}

func (r *conversationReader) Read(ctx context.Context, file conversationFile) (conversationResult, error) {
	var value conversationResult
	if err := ctx.Err(); err != nil {
		return value, err
	}
	info, err := os.Lstat(file.path)
	if errors.Is(err, os.ErrNotExist) {
		return value, nil
	}
	if err != nil {
		return value, err
	}
	if !info.Mode().IsRegular() {
		return value, faults.Errorf(diagcatalog.SqliteSessionDatabaseMustBeARegularFile, file.path)
	}
	stamp, err := conversationStamp(file.path, info)
	if err != nil {
		return value, err
	}
	value, cached := catalogMetadata.get(file.path, stamp, time.Now())
	if cached && !file.preview {
		value.conversation.LastRequest, value.conversation.RequestImage, value.conversation.RequestClipped = "", false, false
		return value, nil
	}
	if cached && (value.previewed || value.conversation.Unavailable != "") {
		return value, nil
	}
	if err := r.open(ctx); err != nil {
		return value, err
	}
	endpoint := platform.FileURL(file.path)
	query := endpoint.Query()
	query.Set("mode", "ro")
	endpoint.RawQuery = query.Encode()
	if _, err := r.db.ExecContext(ctx, "ATTACH DATABASE ? AS candidate", endpoint.String()); err != nil {
		return value, faults.Errorf(diagcatalog.SqliteRead, file.path, err)
	}
	if !cached {
		value, err = r.readAttached(ctx, file.id, file.group)
		if err != nil {
			return value, faults.Errorf(diagcatalog.SqliteRead, file.path, err)
		}
	}
	if file.preview && value.conversation.Unavailable == "" {
		value.previewed = r.previewRequest(ctx, &value.conversation)
	}
	// Detach releases the file even after cancellation. SQLite's busy timeout
	// bounds cleanup; the worker closes its connection on any detach failure.
	if _, err := r.db.ExecContext(context.WithoutCancel(ctx), "DETACH DATABASE candidate"); err != nil {
		return value, err
	}
	if after, err := os.Lstat(file.path); err == nil {
		if current, err := conversationStamp(file.path, after); err == nil && current == stamp {
			catalogMetadata.put(file.path, stamp, value, time.Now())
		}
	}
	return value, nil
}

func (r *conversationReader) readAttached(ctx context.Context, id, group string) (conversationResult, error) {
	var version int
	if err := r.db.QueryRowContext(ctx, "PRAGMA candidate.user_version").Scan(&version); err != nil {
		return conversationResult{}, err
	}
	if version != schemaVersion {
		if !sessionstate.ValidID(id) {
			return conversationResult{}, faults.Errorf(diagcatalog.SqliteInvalidStoredConversationIdentity)
		}
		at := time.Time{}
		return conversationResult{conversation: sessionstate.Conversation{Session: sessionstate.Session{ID: id, DisplayRoot: group}, Summary: "Unavailable saved conversation", Updated: at.Format(time.RFC3339Nano), Unavailable: fmt.Sprintf("unsupported saved schema %d; required %d; original preserved", version, schemaVersion)}, updated: at}, nil
	}
	if err := checkSchemaRevisions(ctx, r.db, "candidate."); err != nil {
		at := time.Time{}
		return conversationResult{conversation: sessionstate.Conversation{Session: sessionstate.Session{ID: id, DisplayRoot: group}, Summary: "Unavailable saved conversation", Updated: at.Format(time.RFC3339Nano), Unavailable: "saved session migration required; original preserved"}, updated: at}, nil
	}

	c, err := parseConversation(r.db.QueryRowContext(ctx, `SELECT id,project_root,display_root,updated_at,COALESCE(NULLIF(o.title,''),s.summary,'') FROM candidate.sessions s JOIN candidate.session_options o USING(singleton) WHERE singleton=1`), id)
	if err != nil {
		return conversationResult{}, err
	}
	if err := r.db.QueryRowContext(ctx, "SELECT pinned FROM candidate.session_options WHERE singleton=1").Scan(&c.Pinned); err != nil {
		return conversationResult{}, err
	}
	key, err := sessionstate.ProjectKey(c.ProjectRoot)
	if err != nil {
		return conversationResult{}, err
	}
	if key != group {
		return conversationResult{}, faults.Errorf(diagcatalog.SqliteSessionProjectDoesNotMatchDirectory)
	}
	updated, err := time.Parse(time.RFC3339Nano, c.Updated)
	return conversationResult{conversation: c, updated: updated}, err
}
