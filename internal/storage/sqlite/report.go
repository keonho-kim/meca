// Purpose: Sum saved conversations and chart completed requests without replaying messages.
// Pattern: On-demand reduction over one leased root database at a time.
// Usage: An empty session selects all projects. A named session stays project-scoped.
// Related: internal/storage/sqlite/catalog.go, internal/storage/sqlite/usage.go.
package sqlite

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
)

func (s *Sessions) UsageReport(ctx context.Context, project, id string) (model.UsageReport, error) {
	report := model.UsageReport{Through: time.Now().UTC().Truncate(24 * time.Hour)}
	if id != "" {
		db, err := s.OpenRead(ctx, project, id)
		if err != nil {
			return report, err
		}
		err = db.addReport(ctx, &report)
		return report, errors.Join(err, db.Close())
	}
	// walkDatabases skips private Team and Swarm directories. The parent already
	// accounts for their usage and emits one final checkpoint per request.
	err := s.walkDatabases(ctx, "", func(path, id, _ string) error {
		db, err := s.openFile(ctx, path, id, "", true)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, sessionstate.ErrNotFound) {
			return nil
		}
		if err == nil {
			err = db.addReport(ctx, &report)
			if closeErr := db.Close(); closeErr != nil {
				return closeErr
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			report.Unavailable++
		}
		return nil
	})
	if report.Unavailable > 0 && report.Total.Cost != nil {
		report.Total.CostPartial = true
	}
	return report, err
}

func (s *Store) addReport(ctx context.Context, report *model.UsageReport) error {
	u, err := s.TokenUsage(ctx, s.session.ID)
	if err != nil {
		return err
	}
	start := report.Through.AddDate(0, 0, 1-len(report.Days))
	rows, err := s.db.QueryContext(ctx, `SELECT substr(created_at,1,10),
		SUM(COALESCE(json_extract(body,'$.statistics.usage.input'),0)+COALESCE(json_extract(body,'$.statistics.usage.output'),0)),
		SUM(COALESCE(json_extract(body,'$.statistics.usage.cost'),0))
		FROM tool_events WHERE kind='run_checkpoint' AND created_at>=? AND json_type(body,'$.statistics.usage')='object'
		GROUP BY 1`, start.Format(time.DateOnly))
	if err != nil {
		return err
	}
	defer rows.Close()
	days := report.Days
	for rows.Next() {
		var day string
		var value model.UsageDay
		if err := rows.Scan(&day, &value.Tokens, &value.Cost); err != nil {
			return err
		}
		date, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return err
		}
		i := int(date.Sub(start) / (24 * time.Hour))
		if i >= 0 && i < len(days) {
			days[i].Cost += value.Cost
			days[i].Tokens += value.Tokens
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	report.Days = days
	report.Total = report.Total.Add(u)
	report.Sessions++
	return nil
}
