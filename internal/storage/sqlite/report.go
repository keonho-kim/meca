// Purpose: Sum saved conversations and chart completed requests without replaying messages.
// Pattern: On-demand reduction over one leased root database at a time.
// Usage: An empty session selects all projects. A named session stays project-scoped.
// Related: internal/storage/sqlite/catalog.go, internal/storage/sqlite/usage.go.
package sqlite

import (
	"cmp"
	"context"
	"errors"
	"math"
	"os"
	"slices"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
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
		finishReport(&report)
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
	finishReport(&report)
	return report, err
}

// Keep one compact JSONB usage value per checkpoint. LIMIT -1 leaves the
// input unbounded but prevents SQLite from flattening the projection into
// the join and reparsing the full event for each field. The first joined
// model (or a missing attribution) owns the request-level counts.
const usageTrend = `WITH requests AS (
	SELECT substr(created_at,1,10) AS day, jsonb_extract(body,'$.statistics.usage') AS u
	FROM tool_events WHERE kind='run_checkpoint' AND created_at>=? LIMIT -1
)
SELECT day, COALESCE(json_extract(c.value,'$.provider'),''),
	COALESCE(SUM(json_extract(c.value,'$.usd')),0),
	COALESCE(MAX(json_extract(c.value,'$.estimated')),0),
	SUM(CASE WHEN COALESCE(c.key,0)=0 THEN
		COALESCE(json_extract(u,'$.input'),0)+COALESCE(json_extract(u,'$.output'),0) ELSE 0 END),
	COALESCE(SUM(json_extract(u,'$.cost')) FILTER (WHERE COALESCE(c.key,0)=0),0),
	COUNT(json_extract(u,'$.cost'))>0,
	MAX(json_extract(u,'$.cost') IS NULL OR COALESCE(json_extract(u,'$.cost_partial'),0))
FROM requests LEFT JOIN jsonb_each(u,'$.costs') AS c
WHERE u IS NOT NULL GROUP BY 1,2`

func (s *Store) addReport(ctx context.Context, report *model.UsageReport) error {
	u, err := s.TokenUsage(ctx, s.session.ID)
	if err != nil {
		return err
	}
	start := report.Through.AddDate(0, 0, 1-len(report.Days))
	rows, err := s.db.QueryContext(ctx, usageTrend, start.Format(time.DateOnly))
	if err != nil {
		return err
	}
	defer rows.Close()
	// Stage this session's small daily totals so a failed scan cannot leak
	// any part of an unreadable session into the combined chart.
	days := report.Days
	var charges []model.ProviderTrend
	var day, provider string
	var value model.UsageDay
	var usd float64
	var estimated bool
	for rows.Next() {
		if err := rows.Scan(&day, &provider, &usd, &estimated, &value.Tokens, &value.Cost, &value.Priced, &value.Partial); err != nil {
			return err
		}
		date, err := time.Parse(time.DateOnly, day)
		if err != nil {
			return err
		}
		i := int(date.Sub(start) / (24 * time.Hour))
		if i < 0 || i >= len(days) {
			continue
		}
		if value.Tokens < 0 || value.Tokens > math.MaxInt64-days[i].Tokens || value.Cost < 0 || usd < 0 || math.IsInf(value.Cost+usd, 0) {
			return fault.Errorf(diag.SqliteInvalidStoredUsageExpectedProviderReportedCounts)
		}
		days[i].Cost += value.Cost
		days[i].Tokens += value.Tokens
		days[i].Priced = days[i].Priced || value.Priced
		days[i].Partial = days[i].Partial || value.Partial
		days[i].Estimated = days[i].Estimated || estimated
		if provider != "" {
			t := trendFor(&charges, provider)
			t.USD[i] += usd
			t.Total += usd
			t.Estimated = t.Estimated || estimated
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	report.Days = days
	for i := range charges {
		mergeTrend(trendFor(&report.Providers, charges[i].Provider), &charges[i])
	}
	report.Total.Accumulate(u)
	report.Sessions++
	return nil
}

func trendFor(trends *[]model.ProviderTrend, name string) *model.ProviderTrend {
	for i := range *trends {
		if (*trends)[i].Provider == name {
			return &(*trends)[i]
		}
	}
	*trends = append(*trends, model.ProviderTrend{Provider: name})
	return &(*trends)[len(*trends)-1]
}

func mergeTrend(dst, src *model.ProviderTrend) {
	dst.Total += src.Total
	dst.Estimated = dst.Estimated || src.Estimated
	for i, amount := range src.USD {
		dst.USD[i] += amount
	}
}

func finishReport(r *model.UsageReport) {
	const named = 4
	slices.SortFunc(r.Total.Costs, func(a, b model.ModelCost) int {
		return cmp.Or(cmp.Compare(b.USD, a.USD), cmp.Compare(a.Provider, b.Provider), cmp.Compare(a.Model, b.Model))
	})
	slices.SortFunc(r.Providers, func(a, b model.ProviderTrend) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), cmp.Compare(a.Provider, b.Provider))
	})
	if len(r.Providers) > named {
		other := model.ProviderTrend{Other: true}
		for i := named; i < len(r.Providers); i++ {
			mergeTrend(&other, &r.Providers[i])
		}
		r.Providers = append(r.Providers[:named], other)
	}
	// Older checkpoints may have a charge without a provider. Never
	// attribute that money to the current selection.
	var unknown model.ProviderTrend
	for i, d := range r.Days {
		missing := d.Cost
		for j := range r.Providers {
			missing -= r.Providers[j].USD[i]
		}
		if missing > 1e-12*math.Abs(d.Cost) {
			unknown.USD[i] = missing
			unknown.Total += missing
		}
	}
	if unknown.Total > 0 {
		r.Providers = append(r.Providers, unknown)
	}
}
