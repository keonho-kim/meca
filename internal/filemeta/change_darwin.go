// Purpose: Expose inode change time independently of the platform's Stat_t spelling.
// Pattern: Native filesystem adapter.
// Usage: File views, skill revisions and SQLite validate file changes without read access noise.
// Related: internal/skills/resource_revision.go, internal/storage/sqlite/conversation_metadata.go.
package filemeta

import "syscall"

func changedAt(stat *syscall.Stat_t) int64 { return stat.Ctimespec.Nano() }
