// Purpose: Restore verified token totals and increment them from new durable usage records.
// Pattern: Incremental projection over the append-only session journal.
// Usage: TUI restoration and native sessionUsage share identity-scoped aggregates.
// Related: internal/storage/sqlite/usage_cache.go, internal/storage/sqlite/events.go.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

// TokenUsage reads only the session ledger, without model or tool runtime restoration.
func (s *Sessions) TokenUsage(ctx context.Context, project, session string) (total modelapi.TokenUsage, resultErr error) {
	store, err := s.OpenRead(ctx, project, session)
	if err != nil {
		return total, err
	}
	defer func() { resultErr = errors.Join(resultErr, store.Close()) }()
	return store.TokenUsage(ctx, session)
}

func (s *Store) TokenUsage(ctx context.Context, session string) (modelapi.TokenUsage, error) {
	if err := s.checkSession(session); err != nil {
		return modelapi.TokenUsage{}, err
	}
	if err := ctx.Err(); err != nil {
		return modelapi.TokenUsage{}, err
	}
	// Most handles only read messages or file references. Bind an aggregate on its
	// first actual usage read, then keep it pinned for this handle's lifetime.
	s.usageOnce.Do(func() {
		if s.usagePool != nil {
			s.usage = s.usagePool.forFile(s.path, s.usageIdentity)
		} else {
			s.usage = &s.localUsage
		}
		s.usagePool = nil
		s.usageIdentity = nil
	})
	projection := s.usage
	release, err := projection.acquire(ctx)
	if err != nil {
		return modelapi.TokenUsage{}, err
	}
	defer release()
	// Group just the unseen tail. Checkpoints contribute timing, never charges.
	rows, err := s.db.QueryContext(ctx, `SELECT
	 MAX(sequence),
	 COALESCE(json_extract(body,'$.usage.costs[0].provider'),'') AS provider,
	 COALESCE(json_extract(body,'$.usage.costs[0].model'),'') AS model,
	 MAX(COALESCE(json_extract(body,'$.usage.costs[0].estimated'),0)),
	 COALESCE(SUM(json_extract(body,'$.usage.input')),0),
	 COALESCE(SUM(json_extract(body,'$.usage.output')),0),
	 SUM(json_extract(body,'$.usage.cost')),
 COUNT(*) FILTER (WHERE kind!='run_checkpoint') > COUNT(json_extract(body,'$.usage.cost')),
 COALESCE(SUM(json_extract(body,'$.usage.cache_read')),0),
 COALESCE(SUM(json_extract(body,'$.usage.cache_write')),0),
COALESCE(SUM(json_extract(body,'$.usage.breakdown.reasoning')),0),
COALESCE(SUM(json_extract(body,'$.usage.breakdown.measured_input')),0),
COALESCE(SUM(json_extract(body,'$.usage.breakdown.measured_output')),0),
COALESCE(SUM(json_extract(body,'$.usage.breakdown.input_usd')),0),
COALESCE(SUM(json_extract(body,'$.usage.breakdown.cache_usd')),0),
COALESCE(SUM(json_extract(body,'$.usage.breakdown.output_usd')),0),
COALESCE(SUM(json_extract(body,'$.usage.cost')) FILTER (WHERE json_extract(body,'$.generation.role')='compaction'),0),
 COUNT(*) FILTER (WHERE kind='usage' AND json_extract(body,'$.generation.role')='compaction'),
 COALESCE(SUM(json_extract(body,'$.usage.breakdown.inference_calls')),0),
 COALESCE(SUM(json_extract(body,'$.usage.breakdown.inference_usd')),0),
 COALESCE(SUM(json_extract(body,'$.usage.breakdown.child_calls')),0),
 COALESCE(SUM(json_extract(body,'$.usage.breakdown.child_usd')),0),
 COALESCE(SUM(json_extract(body,'$.usage.breakdown.retry_calls')),0),
 COALESCE(SUM(json_extract(body,'$.usage.breakdown.retry_usd')),0),
 COALESCE(SUM(json_extract(body,'$.usage.breakdown.single_tokens')),0),
 COALESCE(SUM(json_extract(body,'$.usage.breakdown.team_tokens')),0),
 COALESCE(SUM(json_extract(body,'$.usage.breakdown.swarm_tokens')),0),

	 COALESCE(SUM(CASE WHEN kind='run_checkpoint' AND json_extract(body,'$.statistics.generation_millis')>0
      THEN json_extract(body,'$.statistics.usage.output') END),0),
 COALESCE(SUM(CASE WHEN kind='run_checkpoint' AND json_extract(body,'$.statistics.generation_millis')>0
      THEN json_extract(body,'$.statistics.generation_millis') END),0),
 COALESCE(SUM(CASE WHEN kind!='usage' THEN 0 WHEN
	  json_type(body,'$.usage.input') IS NOT 'integer' OR
	  json_type(body,'$.usage.output') IS NOT 'integer' OR
	  EXISTS (SELECT 1 FROM json_each(body,'$.usage') WHERE key NOT IN ('input','output','cost','cache_read','cache_write','costs','breakdown')
 OR (key IN ('cache_read','cache_write') AND (type!='integer' OR value<0 OR value>json_extract(body,'$.usage.input')) )) OR
	  (json_type(body,'$.usage.cost') IS NOT NULL AND json_type(body,'$.usage.cost') NOT IN ('integer','real','null')) OR
	  json_extract(body,'$.usage.cost') < 0 OR
	  (json_type(body,'$.usage.costs') IS NOT NULL AND (
	   json_type(body,'$.usage.costs') != 'array' OR json_array_length(body,'$.usage.costs') != 1 OR
	   json_type(body,'$.usage.costs[0].provider') IS NOT 'text' OR
	   json_type(body,'$.usage.costs[0].model') IS NOT 'text' OR
	   json_extract(body,'$.usage.costs[0].usd') IS NOT json_extract(body,'$.usage.cost')
	  )) OR
	  json_extract(body,'$.usage.input') NOT BETWEEN 0 AND ? OR
	  json_extract(body,'$.usage.output') NOT BETWEEN 0 AND ?
	 THEN 1 ELSE 0 END),0)
	 FROM tool_events WHERE kind IN ('usage','generation_finished','run_checkpoint') AND sequence>?
	 GROUP BY provider,model`, modelapi.MaxCallTokens, modelapi.MaxCallTokens, projection.sequence)
	if err != nil {
		return modelapi.TokenUsage{}, err
	}
	defer rows.Close()
	sequence, total := projection.sequence, projection.total
	for rows.Next() {
		var delta modelapi.TokenUsage
		var row modelapi.ModelCost
		var cost sql.NullFloat64
		var invalid int
		var last int64
		if err := rows.Scan(&last, &row.Provider, &row.Model, &row.Estimated, &delta.Input, &delta.Output, &cost, &delta.CostPartial, &delta.CacheRead, &delta.CacheWrite,
			&delta.Breakdown.Reasoning, &delta.Breakdown.MeasuredInput, &delta.Breakdown.MeasuredOutput, &delta.Breakdown.InputUSD, &delta.Breakdown.CacheUSD, &delta.Breakdown.OutputUSD, &delta.Breakdown.CompactUSD, &delta.Breakdown.CompactCalls,
			&delta.Breakdown.InferenceCalls, &delta.Breakdown.InferenceUSD, &delta.Breakdown.ChildCalls, &delta.Breakdown.ChildUSD, &delta.Breakdown.RetryCalls, &delta.Breakdown.RetryUSD,
			&delta.Breakdown.SingleTokens, &delta.Breakdown.TeamTokens, &delta.Breakdown.SwarmTokens, &delta.TimedOutput, &delta.TimedMillis, &invalid); err != nil {
			return modelapi.TokenUsage{}, err
		}
		if invalid != 0 {
			return modelapi.TokenUsage{}, faults.Errorf(diagcatalog.SqliteInvalidStoredUsageExpectedProviderReportedCounts)
		}
		if cost.Valid {
			delta.Cost = &cost.Float64
			if row.Provider != "" || row.Model != "" {
				row.USD = cost.Float64
				delta.Costs = []modelapi.ModelCost{row}
			}
		}
		sequence = max(sequence, last)
		total = total.Add(delta)
	}
	if err := rows.Err(); err != nil {
		return modelapi.TokenUsage{}, err
	}
	if err := total.CheckTotals(); err != nil {
		return modelapi.TokenUsage{}, err
	}
	// A failed tail never advances the cursor or hides invalid durable records.
	projection.sequence, projection.total = sequence, total
	return s.withChildUsage(ctx, total)
}
