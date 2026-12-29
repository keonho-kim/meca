// Purpose: Verify overlapping calls, isolated scopes and one-time settlement under virtual time.
// Pattern: Request-level behavior test.
// Usage: go test -race ./internal/agent/usage.
// Related: internal/agent/usage/request.go, internal/agent/usage/snapshot.go.
package usage

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/record"
)

func TestParallelWorkSharesTimeAndPreservesChildBalances(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root := New(time.Now())
		team := root.Child()
		team.AddTiming(2*time.Second, 300*time.Millisecond)
		root.ObserveContext(model.ContextMeasurement{Input: 5, Window: 1024, Source: "usage"})
		peer := team.Peer()
		first := peer.Begin()
		time.Sleep(time.Second)
		second := root.Child().Begin()
		speed := record.ModelActivity{FirstOutput: time.Now(), Speed: record.OutputSpeed{Throughput: record.Throughput{Output: 10, Duration: time.Second}}}
		speed.ReceivedBytes = 100
		first.Observe(&model.TokenUsage{Input: 20, Output: 3}, speed)
		first.Observe(&model.TokenUsage{Input: 20, Output: 30, Cost: new(0.01)}, speed)
		second.Observe(&model.TokenUsage{Input: 10, Output: 20}, speed)
		live := root.Snapshot(false)
		if live.ModelWaitMillis != 2000 || live.PreparationMillis != 300 || live.ReceivedBytes != 0 {
			t.Fatal(live)
		}
		first.Observe(nil, record.ModelActivity{ReceivedBytes: 256})
		if first.owner.Snapshot(false).ReceivedBytes != 256 {
			t.Fatal("live output missing")
		}
		if live.TPS == nil || *live.TPS != 10 || live.ThroughputTPS == nil || *live.ThroughputTPS != 20 || live.ActiveCalls != 2 || live.Usage.Output != 50 {
			t.Fatal(live)
		}
		time.Sleep(time.Second)
		first.Finish(2 * time.Second)
		peer.ObserveContext(model.ContextMeasurement{Input: 20, Window: 512, Source: "usage"})
		if team.Snapshot(false).LastContext.Input != 20 || root.Snapshot(false).LastContext.Input != 5 {
			t.Fatal("different agents' windows were mixed")
		}
		first.Finish(2 * time.Second)
		time.Sleep(2 * time.Second)
		if s := root.Snapshot(false); s.TPS != nil || s.AverageTPS == nil || *s.AverageTPS != 15 {
			t.Fatal("stale live rate")
		}
		second.Finish(3 * time.Second)
		time.Sleep(5 * time.Second)
		retry := root.Begin()
		time.Sleep(time.Second)
		retry.Observe(&model.TokenUsage{Input: 10, Output: 10, Cost: new(0.02)}, record.ModelActivity{})
		retry.Finish(time.Second)
		got := root.Snapshot(true)
		if got.ElapsedMillis != 10000 || got.ActiveMillis != 5000 || got.FirstOutputMillis == nil || *got.FirstOutputMillis != 1000 || got.TPS == nil || *got.TPS != 10 || got.ThroughputTPS == nil || *got.ThroughputTPS != 12 {
			t.Fatal(got)
		}
		if u := got.Usage; u.Input != 40 || u.Output != 60 || u.Cost == nil || *u.Cost != 0.03 || !u.CostPartial {
			t.Fatal(u)
		}
		balance := got.WithSession(model.TokenUsage{TimedOutput: 20, TimedMillis: 2000})
		if avg := balance.SessionUsage.SessionTPS(); avg == nil || *avg != 10 {
			t.Fatal(avg)
		}
		if team.Snapshot(true).Usage.Output != 30 || live.Usage.Output != 50 {
			t.Fatal("child or previously published snapshot changed")
		}
	})
}

func TestPublishedTotalsAreIndependentOfLaterPeerCharges(t *testing.T) {
	root := New(time.Now())
	peer := root.Child().Peer()
	add := func(tokens int64, cost float64) {
		a := peer.Begin()
		a.Observe(&model.TokenUsage{Input: tokens, CacheRead: tokens / 2, Cost: &cost, Costs: []model.ModelCost{{Provider: "p", Model: "test", USD: cost}}}, record.ModelActivity{})
		a.Finish(time.Second)
	}
	add(10, 0.25)
	first := root.Snapshot(false).Usage
	add(30, 0.5)
	last := root.Snapshot(true).Usage
	if first.Input != 10 || *first.Cost != 0.25 || first.Costs[0].USD != 0.25 ||
		last.Input != 40 || last.CacheRead != 20 || *last.Cost != 0.75 || last.Costs[0].USD != 0.75 {
		t.Fatal(first, last)
	}
}
