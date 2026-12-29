// Purpose: Define validated final request measurements shared by persistence and presentation.
// Pattern: Immutable execution record contract.
// Usage: Runtime publishes statistics; event validation and terminal history consume them.
// Related: internal/agent/record/events.go, internal/agent/usage/snapshot.go.
package record

import (
	"math"
	"time"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Statistics struct {
	LastContext       *modelapi.ContextMeasurement `json:"last_context,omitempty"`
	ReceivedBytes     int64                        `json:"-"`
	ModelWaitMillis   int64                        `json:"model_wait_millis,omitempty"`
	PreparationMillis int64                        `json:"preparation_millis,omitempty"`
	ThroughputTPS     *float64                     `json:"throughput_tps,omitempty"`
	AverageTPS        *float64                     `json:"-"`
	ActiveCalls       int                          `json:"-"`
	PendingUsage      int                          `json:"-"`
	SettledOutput     int64                        `json:"-"`
	WaitingSince      time.Time                    `json:"-"`
	ActiveMillis      int64                        `json:"active_millis,omitempty"`
	FirstOutputMillis *int64                       `json:"first_output_millis,omitempty"`
	TPS               *float64                     `json:"tps,omitempty"`
	SessionUsage      *modelapi.TokenUsage         `json:"-"`
	CodeExecutions    int64                        `json:"code_executions"`
	ToolExecutions    int64                        `json:"tool_executions"`
	Concurrent        bool                         `json:"concurrent,omitempty"`
	ElapsedMillis     int64                        `json:"elapsed_millis"`
	GenerationMillis  int64                        `json:"generation_millis"`
	Usage             *modelapi.TokenUsage         `json:"usage,omitempty"`
}

// WithSession combines a fixed pre-request balance with the latest absolute request snapshot.
func (s Statistics) WithSession(baseline modelapi.TokenUsage) Statistics {
	if s.Usage != nil {
		baseline = baseline.Add(*s.Usage)
		if s.GenerationMillis > 0 {
			output := s.Usage.Output
			if s.ActiveCalls > 0 {
				output = s.SettledOutput
			}
			baseline.TimedOutput += output
			baseline.TimedMillis += s.GenerationMillis
		}
	}
	s.SessionUsage = &baseline
	return s
}

// CompletedRate retains the original measurement on saved records without active time.
func (s Statistics) CompletedRate() *float64 {
	if s.TPS != nil || s.Usage == nil || s.ActiveMillis > 0 || s.Concurrent {
		return s.TPS
	}
	return (Throughput{Output: s.Usage.Output, Duration: time.Duration(s.GenerationMillis) * time.Millisecond}).Rate()
}

func (s Statistics) check() error {
	invalidFirst := s.FirstOutputMillis != nil && (*s.FirstOutputMillis < 0 || *s.FirstOutputMillis > s.ElapsedMillis)
	invalidSpeed := s.TPS != nil && (s.Usage == nil || *s.TPS < 0 || math.IsNaN(*s.TPS) || math.IsInf(*s.TPS, 0))
	if rate := s.ThroughputTPS; rate != nil && (s.Usage == nil || *rate < 0 || math.IsNaN(*rate) || math.IsInf(*rate, 0)) {
		return faults.Errorf(diagcatalog.RecordInvalidRequestMeasurementDuration)
	}
	if !s.LastContext.Valid() || s.ModelWaitMillis < 0 || s.PreparationMillis < 0 || invalidFirst || invalidSpeed || s.ActiveMillis < 0 || s.ActiveMillis > s.ElapsedMillis ||
		s.CodeExecutions < 0 || s.ToolExecutions < 0 || s.ElapsedMillis < 0 || s.GenerationMillis < 0 ||
		!s.Concurrent && s.GenerationMillis > s.ElapsedMillis {
		return faults.Errorf(diagcatalog.RecordInvalidRequestMeasurementDuration)
	}
	if s.Usage == nil {
		if s.GenerationMillis != 0 {
			return faults.Errorf(diagcatalog.RecordGenerationMeasurementRequiresReportedTokenUsage)
		}
	} else if err := s.Usage.CheckTotals(); err != nil {
		return err
	}
	return nil
}
