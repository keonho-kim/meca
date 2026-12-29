// Purpose: Freeze reported usage and separate per-call speed from combined throughput.
// Pattern: Bounded reduction over active attempts.
// Usage: Terminal and server read live snapshots, journals persist final measurements.
// Related: internal/agent/usage/request.go, internal/agent/record/statistics.go.
package usage

import (
	"time"

	"github.com/keonho-kim/meca/internal/agent/record"
)

// RefreshInterval bounds presentation updates without delaying completion.
const RefreshInterval = 250 * time.Millisecond

// ElapsedMillis uses the same immutable origin for assignments and usage.
func (r *Request) ElapsedMillis(at time.Time) int64 {
	if r == nil {
		return 0
	}
	return at.Sub(r.started).Milliseconds()
}

// Snapshot never includes time spent exclusively in tool work, queues or retry backoff.
func (r *Request) Snapshot(final bool) record.Statistics {
	if r == nil {
		return record.Statistics{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	s := record.Statistics{LastContext: r.lastContext, ElapsedMillis: r.ElapsedMillis(now), Concurrent: r.concurrent,
		CodeExecutions: r.code, ToolExecutions: r.tools, GenerationMillis: r.measured.Milliseconds()}
	s.ModelWaitMillis = r.queue.Milliseconds()
	s.PreparationMillis = r.preparation.Milliseconds()
	if !r.first.IsZero() {
		s.FirstOutputMillis = new(max(0, r.first.Sub(r.started).Milliseconds()))
	}
	active := r.busy
	if len(r.active) > 0 {
		active += now.Sub(r.busySince)
	}
	s.ActiveMillis = active.Milliseconds()
	t := r.done
	t.tokens = t.tokens.Clone()
	var speed float64
	samples := 0
	s.ActiveCalls = len(r.active)
	s.SettledOutput = r.done.tokens.Output
	if !final && r.done.received && r.measured > 0 {
		s.AverageTPS = new(float64(s.SettledOutput) / r.measured.Seconds())
	}
	for a := range r.active {
		if !final && a.owner == r {
			s.ReceivedBytes += a.received
		}
		if len(r.active) == 1 && !a.produced && !a.reported {
			s.WaitingSince = a.started
		}
		if a.reported {
			t.add(&a.current)
		} else {
			s.PendingUsage++
		}
		if now.Sub(a.sample) <= 2*time.Second && a.speed.Duration > 0 {
			speed += float64(a.speed.Output) / a.speed.Duration.Seconds()
			samples++
		}
	}
	if t.received {
		u := t.tokens
		if u.Cost != nil && t.missing {
			u.CostPartial = true
		}
		s.Usage = &u
		if final {
			if r.measured > 0 {
				s.TPS = new(float64(u.Output) / r.measured.Seconds())
			}
			if active > 0 {
				s.ThroughputTPS = new(float64(u.Output) / active.Seconds())
			}
		} else if samples > 0 {
			s.TPS = new(speed / float64(samples))
			s.ThroughputTPS = new(speed)
		}
	}
	return s
}
