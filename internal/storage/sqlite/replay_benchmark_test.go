// Purpose: Measure context projection and wire size from a disposable session snapshot.
// Pattern: Opt-in offline benchmark with aggregate counters and no model or tool execution.
// Usage: See docs/development.md. The caller supplies an already migrated copy.
// Related: internal/agent/context/request.go, internal/provider/protocol/encoder.go.
package sqlite

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/compact"
	projection "github.com/keonho-kim/meca/internal/agent/context"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/protocol"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	local "github.com/keonho-kim/meca/internal/tools/local/catalog"
	team "github.com/keonho-kim/meca/internal/tools/team/catalog"
)

type replayStep struct {
	start, end int
	compactAt  int64
	run        string
}
type replayJournal struct {
	messages     []model.Message
	steps        []replayStep
	compactCalls int
}

// Rebuild the tail at recorded compactions. Historical summary revisions and
// transient peer views are not journal messages and are deliberately excluded.
func loadReplay(ctx context.Context, s *Store, maxRuns int) (replayJournal, error) {
	var j replayJournal
	messages, err := s.ContextMessages(ctx, s.session.ID, 0, 256<<20, false, nil)
	if err != nil {
		return j, err
	}
	j.messages = messages
	rows, err := s.db.QueryContext(ctx, `SELECT t.sequence,t.kind,coalesce(json_extract(e.body,'$.run_id'),''), coalesce(json_extract(e.body,'$.generation.role'),'')
 FROM timeline t LEFT JOIN tool_events e ON t.kind='event' AND e.sequence=t.source_sequence
 WHERE t.kind='message' OR e.kind='usage' ORDER BY t.sequence`)
	if err != nil {
		return j, err
	}
	defer rows.Close()
	var positions []int64
	var last string
	var runs int
	for rows.Next() {
		var at int64
		var kind, run, role string
		if err := rows.Scan(&at, &kind, &run, &role); err != nil {
			return j, err
		}
		if kind == "message" {
			positions = append(positions, at)
			continue
		}
		if run != last {
			last = run
			runs++
		}
		if maxRuns > 0 && runs > maxRuns {
			break
		}
		if role == "compaction" {
			j.compactCalls++
			j.steps = append(j.steps, replayStep{compactAt: at})
		} else if role == "agent" {
			j.steps = append(j.steps, replayStep{end: len(positions), run: run})
		}
	}
	if err := rows.Err(); err != nil {
		return j, err
	}
	if err := rows.Close(); err != nil {
		return j, err
	}
	start := 0
	live := j.steps[:0]
	for _, step := range j.steps {
		if step.compactAt > 0 {
			edge, e := s.CompactionBoundary(ctx, s.session.ID, step.compactAt, compact.Defaults().KeepRecentTokens*3)
			if e != nil {
				return j, e
			}
			start, _ = slices.BinarySearch(positions, edge+1)
			continue
		}
		step.start = start
		live = append(live, step)
	}
	j.steps = live
	return j, nil
}

func BenchmarkJournalProjection(b *testing.B) {
	dir := os.Getenv("MECA_REPLAY_DIR")
	if dir == "" {
		b.Skip("requires a disposable migrated snapshot")
	}
	limit, err := strconv.Atoi(os.Getenv("MECA_REPLAY_RUNS"))
	if err != nil && os.Getenv("MECA_REPLAY_RUNS") != "" || limit < 0 {
		b.Fatal("invalid run count")
	}
	selected := connection.Selection{Connection: connection.Connection{Kind: connection.OpenAI}, Model: os.Getenv("MECA_REPLAY_MODEL")}
	pricing := selected.Pricing()
	var single, peers []replayJournal
	ctx := b.Context()
	err = walkMigrationDatabases(ctx, dir, func(path, id string) error {
		parent := filepath.Dir(filepath.Dir(path))
		nested := filepath.Base(filepath.Dir(parent)) == ".team"
		// Exclude Swarm coordinators and public room logs.
		var sessions Sessions
		s, e := sessions.openFile(ctx, path, id, "", true)
		if e != nil {
			return e
		}
		defer s.Close()
		var shared bool
		if e = s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM swarm_jobs) OR EXISTS(SELECT 1 FROM team_members)").Scan(&shared); e != nil || shared {
			return e
		}
		if nested {
			root := filepath.Dir(filepath.Dir(parent))
			owner := filepath.Base(parent)
			pub, e := sessions.openFile(ctx, filepath.Join(root, owner+".db"), owner, "", true)
			if e != nil {
				return e
			}
			defer pub.Close()
			var peer bool
			if e = pub.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM team_members WHERE session_id=?)", id).Scan(&peer); e != nil || !peer {
				return e
			}
			s.room = pub
		}
		j, e := loadReplay(ctx, s, limit)
		if e != nil || len(j.steps) == 0 {
			return e
		}
		if nested {
			peers = append(peers, j)
		} else {
			single = append(single, j)
		}
		return nil
	})
	if err != nil {
		b.Fatal("cannot restore snapshot", err)
	}
	for _, profile := range []prompt.Profile{prompt.Single, prompt.Team} {
		set := single
		catalog := codemode.Catalog{Tools: local.AvailableDefinitions(local.Capabilities{Browser: false, WebFetch: false, Servers: ""})}
		if profile == prompt.Team {
			set = peers
			catalog.Tools = team.Extend(catalog.Tools)
		}
		if len(set) == 0 {
			continue
		}
		b.Run(string(profile), func(b *testing.B) {
			tools := []tool.Definition{catalog.SizedDefinition(catalog.DefinitionBytes())}
			base := projection.Input{System: prompt.DefaultsFor(profile).System, MaxBytes: 256 << 20, TeamUpdates: profile == prompt.Team, PreservePrefix: true, Pricing: pricing, Redact: func(s string) string { return s }, RedactionVersion: func() int { return 0 }}
			base.Request = model.Request{ModelID: "replay", MaxOutput: 8192, Tools: tools}
			var size, novel, calls, summaries int
			b.ReportAllocs()
			for b.Loop() {
				size, novel, calls, summaries = 0, 0, 0, 0
				for _, j := range set {
					var enc protocol.Encoder
					var last string
					var start int
					base.Projection = nil
					var previous, current bytes.Buffer
					summaries += j.compactCalls
					for _, step := range j.steps {
						if base.Projection == nil || last != step.run {
							enc.Clear()
							base.Projection = nil
							previous.Reset()
							last = step.run
						}
						// A compaction replaces the journal even within one run.
						if base.Projection == nil || start != step.start {
							base.Projection = new(projection.Projection)
							start = step.start
						}
						base.Messages = j.messages[step.start:step.end]
						req, e := projection.BuildJournal(base)
						if e != nil {
							b.Fatal(e)
						}
						var ctl protocol.Controls
						parts, e := enc.RequestMessages(b.Context(), connection.OpenAI, req, ctl)
						if e != nil {
							b.Fatal(e)
						}
						_, body, e := enc.Encode(connection.OpenAI, "", nil, req, parts, ctl)
						if e != nil {
							b.Fatal(e)
						}
						current.Reset()
						current.Grow(body.Len())
						if _, e = io.Copy(&current, body.Reader()); e != nil {
							b.Fatal(e)
						}
						base.Projection.Reclaim(req.Messages)
						prefix := 0
						x, y := previous.Bytes(), current.Bytes()
						for len(x)-prefix >= 1024 && len(y)-prefix >= 1024 && bytes.Equal(x[prefix:prefix+1024], y[prefix:prefix+1024]) {
							prefix += 1024
						}
						for prefix < min(len(x), len(y)) && x[prefix] == y[prefix] {
							prefix++
						}
						size += len(y)
						novel += len(y) - prefix
						previous, current = current, previous
						calls++
					}
				}
			}
			b.ReportMetric(float64(len(set)), "sessions")
			b.ReportMetric(float64(calls), "requests")
			b.ReportMetric(float64(summaries), "compactions")
			b.ReportMetric(float64(size), "wire-B")
			b.ReportMetric(float64(novel), "suffix-B")
		})
	}
}
