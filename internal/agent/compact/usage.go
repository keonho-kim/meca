// Purpose: Define current-context compaction budgets and byte-based fallback estimates.
// Pattern: Simple Module.
// Usage: Configuration and request runtime use Settings and TokenCount.
// Related: internal/config/settings.go, internal/agent/compact/controller.go.
package compact

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const MaxBodyBytes = 16 * 1024 * 1024

const bytesPerToken int64 = 3

type Settings struct {
	KeepRecentTokens int `toml:"keep_recent_tokens"`
	MaxSummaryBytes  int `toml:"max_summary_bytes"`
	MaxInputBytes    int `toml:"max_input_bytes"`
}

const recentFloor = 25_600

func Defaults() Settings {
	return Settings{KeepRecentTokens: recentFloor, MaxSummaryBytes: MaxBodyBytes, MaxInputBytes: MaxBodyBytes}
}

func (s Settings) Check() error {
	if s.KeepRecentTokens < 0 || s.KeepRecentTokens > MaxBodyBytes || s.MaxSummaryBytes < 1024 || s.MaxSummaryBytes > MaxBodyBytes || s.MaxInputBytes < 8192 || s.MaxInputBytes > MaxBodyBytes {
		return faults.Errorf(diagcatalog.CompactInvalidCompactionSettings)
	}
	return nil
}

// RecentTokens reserves an agent-local tail. A configured positive value is
// a floor. Leave room for a summary and the next response on small servers.
func (s Settings) RecentTokens(window int) int {
	if s.KeepRecentTokens == 0 {
		return 0
	}
	keep := max(recentFloor, s.KeepRecentTokens, window/8)
	if window > 0 && keep >= Threshold(window) {
		return max(1, window/4)
	}
	return keep
}

// TextBytes converts a token target using measured density. Never
// extrapolate from encoded images or mix the measurements of two agents.
func (o Occupancy) TextBytes(tokens int) int {
	if tokens <= 0 {
		return 0
	}
	if o.tokens <= 0 || o.images != [32]byte{} {
		return tokens * int(bytesPerToken)
	}
	return max(1, int(float64(tokens)*float64(o.bytes)/float64(o.tokens)))
}

type TokenCount struct {
	Amount    int64
	Estimated bool
	Kind      string
}

// EstimateBytes approximates mixed code and multilingual requests at three UTF-8
// bytes per token. It is only a compaction trigger, never displayed provider usage.
func EstimateBytes(bytes int64) TokenCount {
	return TokenCount{Amount: (bytes + bytesPerToken - 1) / bytesPerToken, Estimated: true, Kind: "request"}
}
