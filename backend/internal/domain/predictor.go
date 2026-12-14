package domain

import "time"

// Strategy selects how the next occurrence is predicted from past reality.
type Strategy string

const (
	// StrategyEMA is an exponential moving average: recent occurrences weigh more.
	StrategyEMA Strategy = "ema"
	// StrategySMA is the plain mean of all confirmed occurrences.
	StrategySMA Strategy = "sma"
	// StrategyAnchor ignores history for the interval: last confirmed + nominal period.
	StrategyAnchor Strategy = "anchor"
)

const DefaultAlpha = 0.3

func (s Strategy) Valid() bool { return s == StrategyEMA || s == StrategySMA || s == StrategyAnchor }

// Predict estimates the next value (an interval or a duration) from observed values.
// nominal is the planned value, used as seed and as fallback.
func Predict(s Strategy, alpha float64, nominal time.Duration, observed []time.Duration) time.Duration {
	if len(observed) == 0 {
		return nominal
	}
	var out time.Duration
	switch s {
	case StrategyAnchor:
		return nominal
	case StrategySMA:
		var sum time.Duration
		for _, o := range observed {
			sum += o
		}
		out = sum / time.Duration(len(observed))
	default: // EMA, seeded with the nominal value
		e := float64(nominal)
		for _, o := range observed {
			e = alpha*float64(o) + (1-alpha)*e
		}
		out = time.Duration(e)
	}
	if out <= 0 {
		return nominal
	}
	return out
}
