// Purpose: Format received USD charges consistently across live headers and completed work summaries.
// Pattern: Pure presentation function.
// Usage: Terminal metrics render cost for reported charges.
// Related: internal/tui/view/tokens.go, internal/tui/transcript/run_summary.go.
package locale

import (
	"golang.org/x/text/number"

	"github.com/keonho-kim/meca/internal/agent/model"
)

func (l Language) Charge(u model.TokenUsage) string {
	label := l.Text("TOTAL COST") + " " + l.Amount(u.Cost, u.Estimated())
	if u.Cost != nil && u.CostPartial {
		label += "+"
	}
	return label
}

func (l Language) Amount(usd *float64, estimated bool) string {
	value := "—"
	if usd != nil {
		value = "$" + l.catalog().printer.Sprint(number.Decimal(*usd, number.MaxFractionDigits(6)))
		if *usd > 0 && *usd < 0.000001 {
			value = l.Format("<$%.6f", 0.000001)
		}
	}
	if estimated {
		return "≈" + value
	}
	return value
}

// Percent takes a ratio, including the cached part of a full input when applicable.
func (l Language) Percent(ratio float64) string {
	return l.catalog().printer.Sprint(number.Percent(ratio, number.MinFractionDigits(1), number.MaxFractionDigits(1)))
}
